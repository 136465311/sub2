package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/shopspring/decimal"
)

// Read the setting saved by account creation/editing or the existing sync flow.
// Probe data, request-time snapshots and cost/revenue ratios are not this setting.
func configuredProfitUpstreamMultiplier(raw sql.NullString, accountExists bool) *string {
	if !accountExists {
		return nil
	}
	if !raw.Valid {
		// Match Account.BillingRateMultiplier's default for an unset account rate.
		value := "1"
		return &value
	}
	if len(raw.String) == 0 || len(raw.String) > 80 {
		return nil
	}
	rate, err := decimal.NewFromString(raw.String)
	if err != nil || rate.Exponent() < -40 || rate.Exponent() > 6 || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1000000)) {
		return nil
	}
	value := rate.String()
	return &value
}

func nullableProfitString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copy := value.String
	return &copy
}

// Read only the rate buckets for the already-paged pairs, in the same database
// snapshot as their totals. This reads saved account settings only, without any
// upstream probe or network dependency.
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
	rows, err := q.QueryContext(ctx, `SELECT ul.user_id,ul.group_id,COALESCE(pcr.multiplier,pc.upstream_multiplier)::text,a.rate_multiplier::text,(a.id IS NOT NULL),COUNT(*)
	 FROM usage_logs ul LEFT JOIN usage_profit_costs pc ON pc.usage_log_id=ul.id `+profitCorrectionJoinSQL("ul", "$1::timestamptz", "$2::timestamptz")+`LEFT JOIN accounts a ON a.id=ul.account_id `+buildWhere(conditions)+`
	 GROUP BY ul.user_id,ul.group_id,COALESCE(pcr.multiplier,pc.upstream_multiplier),a.rate_multiplier,(a.id IS NOT NULL)`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	type rates struct {
		values            map[string]decimal.Decimal
		account, override bool
	}
	buckets := make(map[string]*rates)
	for rows.Next() {
		var user, count int64
		var group sql.NullInt64
		var override sql.NullString
		var configured sql.NullString
		var accountExists bool
		if err := rows.Scan(&user, &group, &override, &configured, &accountExists, &count); err != nil {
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
		if override.Valid {
			if rate, err := parseProfitRecalculationRate(override.String); err == nil {
				text := rate.String()
				value = &text
				set.override = true
			}
		} else {
			value = configuredProfitUpstreamMultiplier(configured, accountExists)
			if value != nil {
				set.account = true
			}
		}
		if value == nil {
			item.UpstreamMultiplierMissingRecords += count
			continue
		}
		rate, _ := decimal.NewFromString(*value)
		set.values[rate.String()] = rate
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range result.Items {
		item := &result.Items[i]
		item.UpstreamRateSource = "unknown"
		item.UpstreamObservedAt = nil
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
		if set.account && set.override {
			item.UpstreamRateSource = "mixed"
		} else if set.override {
			item.UpstreamRateSource = "override"
		} else {
			item.UpstreamRateSource = "account"
		}
	}
	return nil
}
