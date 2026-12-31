package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/shopspring/decimal"
)

// A declaration is current probe data, not a historical per-request snapshot.
// In particular account_rate_multiplier is a configured request-time value and
// must never be silently presented as an upstream declaration.
func declaredProfitUpstreamMultiplier(raw []byte, now time.Time) (*string, *time.Time) {
	var snapshot struct {
		Status     string     `json:"status"`
		ReceivedAt *time.Time `json:"received_at"`
		FreshUntil *time.Time `json:"fresh_until"`
		Data       struct {
			Object        string          `json:"object"`
			SchemaVersion int             `json:"schema_version"`
			BillingScope  string          `json:"billing_scope"`
			Resolved      json.RawMessage `json:"resolved_rate_multiplier"`
			ObservedAt    *time.Time      `json:"observed_at"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &snapshot) != nil || snapshot.Status != "ok" || snapshot.ReceivedAt == nil || snapshot.FreshUntil == nil ||
		snapshot.ReceivedAt.After(now.Add(time.Minute)) || !snapshot.FreshUntil.After(now) || !snapshot.FreshUntil.After(*snapshot.ReceivedAt) {
		return nil, nil
	}
	if snapshot.Data.Object != "sub2api.key_billing" || snapshot.Data.SchemaVersion != 1 || snapshot.Data.BillingScope != "token" {
		return nil, nil
	}
	text := string(snapshot.Data.Resolved)
	// Only a JSON number is a declaration; numeric-looking strings are not.
	if len(text) == 0 || len(text) > 80 || text[0] == '"' || text == "null" {
		return nil, nil
	}
	numeric, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(numeric) || math.IsInf(numeric, 0) || numeric < 0 || numeric > 1000000 {
		return nil, nil
	}
	rate, err := decimal.NewFromString(text)
	if err != nil || rate.Exponent() < -40 || rate.Exponent() > 6 || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1000000)) {
		return nil, nil
	}
	value := rate.String()
	observed := snapshot.ReceivedAt.UTC()
	if snapshot.Data.ObservedAt != nil && !snapshot.Data.ObservedAt.After(now.Add(time.Minute)) {
		observed = snapshot.Data.ObservedAt.UTC()
	}
	return &value, &observed
}

func nullableProfitString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copy := value.String
	return &copy
}

// Read only the rate buckets for the already-paged pairs, in the same database
// snapshot as their totals. JSON is decoded in Go rather than casting untrusted
// JSON strings to timestamps/numbers inside a SQL query.
func loadProfitGroupUpstreamRates(ctx context.Context, q sqlExecutor, input usagestats.ProfitRecalculationInput, result *usagestats.ProfitRecalculationGroups) error {
	if len(result.Items) == 0 {
		return nil
	}
	conditions := []string{"ul.actual_cost > 0", "ul.created_at >= $1", "ul.created_at < $2"}
	args := []any{input.StartTime, input.EndTime}
	pairs := make([]string, 0, len(result.Items))
	indices := make(map[string]int, len(result.Items))
	for i := range result.Items {
		item := &result.Items[i]
		indices[item.GroupKey] = i
		pairs = append(pairs, fmt.Sprintf("(ul.user_id=$%d AND ul.group_id IS NOT DISTINCT FROM $%d::bigint)", len(args)+1, len(args)+2))
		args = append(args, item.UserID, item.GroupID)
	}
	conditions = append(conditions, "("+strings.Join(pairs, " OR ")+")")
	rows, err := q.QueryContext(ctx, `SELECT ul.user_id,ul.group_id,pc.upstream_multiplier::text,a.extra->'upstream_billing_probe',COUNT(*)
	 FROM usage_logs ul LEFT JOIN usage_profit_costs pc ON pc.usage_log_id=ul.id LEFT JOIN accounts a ON a.id=ul.account_id `+buildWhere(conditions)+`
	 GROUP BY ul.user_id,ul.group_id,pc.upstream_multiplier,a.extra->'upstream_billing_probe'`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	type rates struct {
		values             map[string]decimal.Decimal
		declared, override bool
	}
	buckets := make(map[string]*rates)
	now := time.Now().UTC()
	for rows.Next() {
		var user, count int64
		var group sql.NullInt64
		var override sql.NullString
		var raw []byte
		if err := rows.Scan(&user, &group, &override, &raw, &count); err != nil {
			return err
		}
		var groupID *int64
		if group.Valid {
			groupID = &group.Int64
		}
		key := profitRecalculationGroupKey(user, groupID)
		i, exists := indices[key]
		if !exists {
			return fmt.Errorf("upstream rate bucket escaped the selected page")
		}
		item := &result.Items[i]
		set := buckets[key]
		if set == nil {
			set = &rates{values: make(map[string]decimal.Decimal)}
			buckets[key] = set
		}
		var value *string
		var observed *time.Time
		if override.Valid {
			if rate, err := parseProfitRecalculationRate(override.String); err == nil {
				text := rate.String()
				value = &text
				set.override = true
			}
		} else {
			value, observed = declaredProfitUpstreamMultiplier(raw, now)
			if value != nil {
				set.declared = true
			}
		}
		if value == nil {
			item.UpstreamMultiplierMissingRecords += count
			continue
		}
		rate, _ := decimal.NewFromString(*value)
		set.values[rate.String()] = rate
		if observed != nil && (item.UpstreamObservedAt == nil || observed.After(*item.UpstreamObservedAt)) {
			item.UpstreamObservedAt = observed
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range result.Items {
		item := &result.Items[i]
		item.UpstreamRateSource = "unknown"
		set := buckets[item.GroupKey]
		if set == nil || len(set.values) == 0 {
			continue
		}
		var min, max decimal.Decimal
		first := true
		for _, rate := range set.values {
			if first || rate.LessThan(min) {
				min = rate
			}
			if first || rate.GreaterThan(max) {
				max = rate
			}
			first = false
		}
		lo, hi := min.String(), max.String()
		item.UpstreamMultiplierMin, item.UpstreamMultiplierMax = &lo, &hi
		item.UpstreamMultiplierCount = int64(len(set.values))
		if set.declared && set.override {
			item.UpstreamRateSource = "mixed"
		} else if set.override {
			item.UpstreamRateSource = "override"
		} else {
			item.UpstreamRateSource = "declared"
		}
	}
	return nil
}
