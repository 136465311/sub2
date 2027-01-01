package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const profitRecalculationLimit = 50000
const profitRecalculationSelectedLimit = 1000

var profitRecalculationRatePattern = regexp.MustCompile(`^\d+(?:\.\d{1,6})?$`)

type profitRecalculationItem struct {
	ID              int64
	UserID          int64
	GroupID         sql.NullInt64
	CreatedAt       time.Time
	Revenue         string
	OldCost         string
	OldCostKnown    bool
	OldOverrideCost sql.NullString
	OldBatchID      sql.NullString
	NewCost         string
	// Omitted in legacy fingerprints so existing consumption previews retain
	// their exact serialized content. Upstream mode fingerprints every new input.
	UpstreamAccountID             int64   `json:",omitempty"`
	UpstreamBaseCost              string  `json:",omitempty"`
	UpstreamBaseKnown             bool    `json:",omitempty"`
	OldUpstreamMultiplier         *string `json:",omitempty"`
	OldOverrideUpstreamMultiplier *string `json:",omitempty"`
	NewUpstreamMultiplier         *string `json:",omitempty"`
}

// A single statement snapshots both the scope membership and effective costs.
// The stored override is authoritative even when a temporary image-price rule
// is enabled elsewhere in the profit analysis screen.
func loadProfitRecalculationItems(ctx context.Context, q sqlExecutor, input usagestats.ProfitRecalculationInput, lock bool) ([]profitRecalculationItem, error) {
	conditions := []string{"ul.actual_cost > 0", "ul.created_at >= $1", "ul.created_at < $2"}
	args := []any{input.StartTime, input.EndTime}
	if input.Scope.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.user_id = $%d", len(args)+1))
		args = append(args, input.Scope.UserID)
	}
	if input.Scope.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.group_id = $%d", len(args)+1))
		args = append(args, input.Scope.GroupID)
	}
	if len(input.Scope.Items) > 0 {
		ids, err := selectedProfitRecalculationIDs(input.Scope)
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, fmt.Sprintf("ul.id = ANY($%d::bigint[])", len(args)+1))
		args = append(args, pq.Array(ids))
	}
	if input.Scope.GroupRates != nil {
		if _, err := selectedProfitRecalculationGroups(input.Scope); err != nil {
			return nil, err
		}
		pairs := make([]string, 0, len(input.Scope.GroupRates))
		for _, group := range input.Scope.GroupRates {
			pairs = append(pairs, fmt.Sprintf("(ul.user_id = $%d AND ul.group_id IS NOT DISTINCT FROM $%d::bigint)", len(args)+1, len(args)+2))
			args = append(args, group.UserID, group.GroupID)
		}
		conditions = append(conditions, "("+strings.Join(pairs, " OR ")+")")
		if input.Scope.SnapshotMaxID > 0 {
			conditions = append(conditions, fmt.Sprintf("ul.id <= $%d", len(args)+1))
			args = append(args, input.Scope.SnapshotMaxID)
		}
	}
	columns := `SELECT ul.id, ul.user_id, ul.group_id, ul.created_at, ul.actual_cost::text,
		(CASE WHEN pc.cost IS NOT NULL THEN pc.cost
		 WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
		   AND ul.account_stats_cost IS NULL THEN 0
		 ELSE COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1) END)::text,
		(pc.cost IS NOT NULL OR NOT (COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image' AND ul.account_stats_cost IS NULL)),
		pc.cost::text, pc.batch_id::text`
	join := ` FROM usage_logs ul LEFT JOIN usage_profit_costs pc ON pc.usage_log_id = ul.id `
	if input.Scope.RateBasis == "upstream" {
		columns += `,ul.account_id,COALESCE(ul.account_stats_cost,ul.total_cost)::text,
		 NOT (COALESCE(NULLIF(ul.billing_mode,''),CASE WHEN ul.image_count>0 THEN 'image' ELSE 'token' END)='image' AND ul.account_stats_cost IS NULL),
		 pc.upstream_multiplier::text,a.rate_multiplier::text,(a.id IS NOT NULL)`
		join += ` LEFT JOIN accounts a ON a.id=ul.account_id `
	}
	query := columns + join + buildWhere(conditions) + ` ORDER BY ul.id LIMIT 50001`
	if lock {
		query += ` FOR UPDATE OF ul`
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]profitRecalculationItem, 0)
	for rows.Next() {
		var item profitRecalculationItem
		values := []any{&item.ID, &item.UserID, &item.GroupID, &item.CreatedAt, &item.Revenue, &item.OldCost, &item.OldCostKnown, &item.OldOverrideCost, &item.OldBatchID}
		var oldUpstream sql.NullString
		var configured sql.NullString
		var accountExists bool
		if input.Scope.RateBasis == "upstream" {
			values = append(values, &item.UpstreamAccountID, &item.UpstreamBaseCost, &item.UpstreamBaseKnown, &oldUpstream, &configured, &accountExists)
		}
		if err := rows.Scan(values...); err != nil {
			return nil, err
		}
		if input.Scope.RateBasis == "upstream" {
			item.OldOverrideUpstreamMultiplier = nullableProfitString(oldUpstream)
			item.OldUpstreamMultiplier = nullableProfitString(oldUpstream)
			if item.OldUpstreamMultiplier == nil {
				item.OldUpstreamMultiplier = configuredProfitUpstreamMultiplier(configured, accountExists)
			}
		}
		items = append(items, item)
		if len(items) > profitRecalculationLimit {
			return nil, infraerrors.BadRequest("PROFIT_RECALCULATION_TOO_LARGE", "Select a smaller interval; at most 50000 usage records may be recalculated at once")
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(input.Scope.Items) > 0 && len(items) != len(input.Scope.Items) {
		return nil, profitRecalculationConflict("Some selected usage details no longer match this scope; reload the list before previewing")
	}
	if len(input.Scope.GroupRates) > 0 {
		found := make(map[string]bool)
		for _, item := range items {
			var group *int64
			if item.GroupID.Valid {
				value := item.GroupID.Int64
				group = &value
			}
			found[profitRecalculationGroupKey(item.UserID, group)] = true
		}
		if len(found) != len(input.Scope.GroupRates) {
			return nil, profitRecalculationConflict("Some selected user/group totals no longer match this scope; reload the list")
		}
	}
	return items, nil
}

func selectedProfitRecalculationGroups(scope usagestats.ProfitRecalculationScope) (map[string]decimal.Decimal, error) {
	if len(scope.GroupRates) == 0 || len(scope.GroupRates) > 100 || scope.Items != nil || scope.Multiplier != "" {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_GROUPS", "Select 1 to 100 user/group totals without other multiplier modes")
	}
	rates := make(map[string]decimal.Decimal, len(scope.GroupRates))
	for _, group := range scope.GroupRates {
		if group.UserID <= 0 || group.UserID > 9007199254740991 || (group.GroupID != nil && (*group.GroupID <= 0 || *group.GroupID > 9007199254740991)) || (scope.UserID > 0 && scope.UserID != group.UserID) || (scope.GroupID > 0 && (group.GroupID == nil || scope.GroupID != *group.GroupID)) {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_GROUPS", "Selected user/group pairs must be valid and within the filter")
		}
		key := profitRecalculationGroupKey(group.UserID, group.GroupID)
		if _, exists := rates[key]; exists {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_GROUPS", "Selected user/group pairs must not repeat")
		}
		rate, err := parseProfitRecalculationRate(group.Multiplier)
		if err != nil {
			return nil, err
		}
		rates[key] = rate
	}
	return rates, nil
}

func selectedProfitRecalculationIDs(scope usagestats.ProfitRecalculationScope) ([]int64, error) {
	if (scope.Items != nil && len(scope.Items) == 0) || len(scope.Items) > profitRecalculationSelectedLimit || (len(scope.Items) > 0 && scope.Multiplier != "") {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_ITEMS", "Select at most 1000 usage details and use a separate multiplier for each selected detail")
	}
	ids := make([]int64, 0, len(scope.Items))
	seen := make(map[int64]bool, len(scope.Items))
	for _, item := range scope.Items {
		if item.UsageLogID <= 0 || item.UsageLogID > 9007199254740991 || seen[item.UsageLogID] {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_ITEMS", "Selected usage detail IDs must be positive and unique")
		}
		seen[item.UsageLogID] = true
		ids = append(ids, item.UsageLogID)
	}
	return ids, nil
}

func summarizeProfitRecalculation(input usagestats.ProfitRecalculationInput, items []profitRecalculationItem) (*usagestats.ProfitRecalculationPreview, string, error) {
	if input.Scope.RateBasis != "" && (input.Scope.RateBasis != "upstream" || input.Scope.GroupRates == nil) {
		return nil, "", infraerrors.BadRequest("INVALID_PROFIT_RATE_BASIS", "Upstream multipliers require explicit grouped selections")
	}
	var groupRates map[string]decimal.Decimal
	if input.Scope.GroupRates != nil {
		var err error
		groupRates, err = selectedProfitRecalculationGroups(input.Scope)
		if err != nil {
			return nil, "", err
		}
	}
	selected := make(map[int64]decimal.Decimal, len(input.Scope.Items))
	if len(input.Scope.Items) > 0 {
		if _, err := selectedProfitRecalculationIDs(input.Scope); err != nil {
			return nil, "", err
		}
		if len(input.Scope.Items) != len(items) {
			return nil, "", profitRecalculationConflict("Selected usage details changed; reload the list")
		}
		for _, item := range input.Scope.Items {
			rate, err := parseProfitRecalculationRate(item.Multiplier)
			if err != nil {
				return nil, "", err
			}
			selected[item.UsageLogID] = rate
		}
	}
	var uniform decimal.Decimal
	if len(selected) == 0 && len(groupRates) == 0 {
		var err error
		uniform, err = parseProfitRecalculationRate(input.Scope.Multiplier)
		if err != nil {
			return nil, "", err
		}
	}
	result := &usagestats.ProfitRecalculationPreview{Scope: input.Scope, MatchedRecords: int64(len(items))}
	revenue, oldCost, oldCoveredRevenue, newCost := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	limit := decimal.NewFromInt(1000000000)
	groupRevenue := make(map[string]decimal.Decimal, len(groupRates))
	groupCosts := make(map[string]decimal.Decimal, len(groupRates))
	groupsSeen := make(map[string]bool, len(groupRates))
	for i := range items {
		item := &items[i]
		rate := uniform
		if len(selected) > 0 {
			var exists bool
			rate, exists = selected[item.ID]
			if !exists {
				return nil, "", profitRecalculationConflict("Selected usage details changed; reload the list")
			}
		}
		var groupKey string
		if len(groupRates) > 0 {
			var group *int64
			if item.GroupID.Valid {
				value := item.GroupID.Int64
				group = &value
			}
			groupKey = profitRecalculationGroupKey(item.UserID, group)
			var exists bool
			rate, exists = groupRates[groupKey]
			if !exists {
				return nil, "", profitRecalculationConflict("Selected user/group membership changed")
			}
			groupsSeen[groupKey] = true
		}
		amount, err := decimal.NewFromString(item.Revenue)
		if err != nil || amount.IsNegative() || amount.GreaterThan(limit) {
			return nil, "", infraerrors.BadRequest("INVALID_PROFIT_AMOUNT", "Usage contains an invalid consumption amount")
		}
		previous, err := decimal.NewFromString(item.OldCost)
		if err != nil || previous.IsNegative() || previous.GreaterThan(limit) {
			return nil, "", infraerrors.BadRequest("INVALID_PROFIT_AMOUNT", "Usage contains an invalid original cost")
		}
		cost := amount.Mul(rate).Round(6)
		if len(groupRates) > 0 {
			basis := amount
			if input.Scope.RateBasis == "upstream" {
				if !item.UpstreamBaseKnown {
					return nil, "", infraerrors.BadRequest("UNKNOWN_PROFIT_UPSTREAM_BASE", "The selected requests contain unknown upstream pricing bases; they cannot be safely recalculated")
				}
				basis, err = decimal.NewFromString(item.UpstreamBaseCost)
				if err != nil || basis.IsNegative() || basis.GreaterThan(limit) {
					return nil, "", infraerrors.BadRequest("INVALID_PROFIT_AMOUNT", "Usage contains an invalid upstream pricing base")
				}
				text := rate.StringFixed(6)
				item.NewUpstreamMultiplier = &text
			}
			// Cumulative rounding distributes the group's exact total across audit
			// rows without negatives or per-request rounding drift.
			groupRevenue[groupKey] = groupRevenue[groupKey].Add(basis)
			if input.Scope.RateBasis == "upstream" && groupRevenue[groupKey].GreaterThan(limit) {
				return nil, "", infraerrors.BadRequest("INVALID_PROFIT_AMOUNT", "Select a smaller interval; upstream pricing bases exceed USD 1 billion")
			}
			rounded := groupRevenue[groupKey].Mul(rate).Round(6)
			cost = rounded.Sub(groupCosts[groupKey])
			groupCosts[groupKey] = rounded
		}
		if cost.GreaterThan(limit) {
			return nil, "", infraerrors.BadRequest("INVALID_PROFIT_AMOUNT", "Calculated costs exceed the supported limit")
		}
		item.NewCost = cost.StringFixed(6)
		revenue = revenue.Add(amount)
		oldCost = oldCost.Add(previous)
		newCost = newCost.Add(cost)
		if item.OldCostKnown {
			oldCoveredRevenue = oldCoveredRevenue.Add(amount)
		} else {
			result.UnknownCostRecords++
		}
	}
	if len(groupRates) > 0 && len(groupsSeen) != len(groupRates) {
		return nil, "", profitRecalculationConflict("A selected user/group total is empty")
	}
	if revenue.GreaterThan(limit) || oldCost.GreaterThan(limit) || newCost.GreaterThan(limit) {
		return nil, "", infraerrors.BadRequest("INVALID_PROFIT_AMOUNT", "Select a smaller interval; totals exceed USD 1 billion")
	}
	oldProfit := oldCoveredRevenue.Sub(oldCost)
	newProfit := revenue.Sub(newCost)
	result.Revenue = revenue.Round(6).InexactFloat64()
	result.OldCost = oldCost.Round(6).InexactFloat64()
	result.OldProfit = oldProfit.Round(6).InexactFloat64()
	result.NewCost = newCost.InexactFloat64()
	result.NewProfit = newProfit.Round(6).InexactFloat64()
	result.CostDelta = newCost.Sub(oldCost).Round(6).InexactFloat64()
	result.ProfitDelta = newProfit.Sub(oldProfit).Round(6).InexactFloat64()
	// Standard content integrity hash, not a client-supplied authority. Include
	// IDs, identities, timestamps, original costs, prior batches and new costs.
	data, err := json.Marshal(items)
	if err != nil {
		return nil, "", err
	}
	hash := sha256.Sum256(data)
	return result, hex.EncodeToString(hash[:]), nil
}

func parseProfitRecalculationRate(raw string) (decimal.Decimal, error) {
	// Bound the decimal representation before parsing to avoid huge exponents.
	if len(raw) == 0 || len(raw) > 20 || !profitRecalculationRatePattern.MatchString(raw) {
		return decimal.Zero, infraerrors.BadRequest("INVALID_PROFIT_MULTIPLIER", "Invalid cost multiplier")
	}
	rate, err := decimal.NewFromString(raw)
	if err != nil || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1000000)) || rate.Exponent() < -6 || !rate.Equal(rate.Round(6)) {
		return decimal.Zero, infraerrors.BadRequest("INVALID_PROFIT_MULTIPLIER", "Invalid cost multiplier")
	}
	return rate, nil
}

func (r *usageLogRepository) PreviewProfitRecalculation(ctx context.Context, input usagestats.ProfitRecalculationInput) (*usagestats.ProfitRecalculationPreview, error) {
	if input.Scope.RateBasis != "" && (input.Scope.RateBasis != "upstream" || input.Scope.GroupRates == nil) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_RATE_BASIS", "Upstream multipliers require explicit grouped selections")
	}
	if input.Scope.SnapshotMaxID != 0 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SNAPSHOT", "Preview snapshot bounds are server assigned")
	}
	if input.CreatedBy <= 0 || (input.Scope.UserID <= 0 && input.Scope.GroupID <= 0) || !input.StartTime.Before(input.EndTime) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "A bounded interval and a specific user or group are required")
	}
	if input.Scope.Items != nil {
		if _, err := selectedProfitRecalculationIDs(input.Scope); err != nil {
			return nil, err
		}
	}
	items, err := loadProfitRecalculationItems(ctx, r.sql, input, false)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, infraerrors.BadRequest("EMPTY_PROFIT_SCOPE", "No consumption records match this scope")
	}
	if input.Scope.GroupRates != nil {
		for _, item := range items {
			if item.ID > input.Scope.SnapshotMaxID {
				input.Scope.SnapshotMaxID = item.ID
			}
		}
	}
	preview, fingerprint, err := summarizeProfitRecalculation(input, items)
	if err != nil {
		return nil, err
	}
	preview.ID = uuid.NewString()
	preview.ExpiresAt = time.Now().UTC().Add(10 * time.Minute)
	scopeJSON, err := json.Marshal(input.Scope)
	if err != nil {
		return nil, err
	}
	previewJSON, err := json.Marshal(preview)
	if err != nil {
		return nil, err
	}
	_, err = r.sql.ExecContext(ctx, `INSERT INTO profit_recalculations
		(id, created_by, scope, start_time, end_time, fingerprint, preview, expires_at)
		VALUES ($1::uuid, $2, $3::jsonb, $4, $5, $6, $7::jsonb, $8)`, preview.ID, input.CreatedBy, string(scopeJSON), input.StartTime, input.EndTime, fingerprint, string(previewJSON), preview.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return preview, nil
}

func profitRecalculationConflict(message string) error {
	return infraerrors.New(409, "PROFIT_RECALCULATION_CONFLICT", message)
}

func (r *usageLogRepository) ConfirmProfitRecalculation(ctx context.Context, id string, actor int64) (*usagestats.ProfitRecalculationPreview, error) {
	if actor <= 0 {
		return nil, infraerrors.Unauthorized("UNAUTHORIZED", "Administrator identity required")
	}
	db := r.db
	if db == nil {
		db, _ = r.sql.(*sql.DB)
	}
	if db == nil {
		return nil, fmt.Errorf("usage repository cannot start a profit accounting transaction")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// All confirms use the same short-lived lock, including overlapping scopes.
	// Combined with SERIALIZABLE and row locks, no concurrent batch can silently
	// overwrite costs calculated from a preview of older authoritative costs.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(731922040)`); err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	var scopeJSON, previewJSON []byte
	var createdBy int64
	var start, end, expires time.Time
	var fingerprint string
	var confirmedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT created_by, scope, start_time, end_time, fingerprint, preview, expires_at, confirmed_at
		FROM profit_recalculations WHERE id = $1::uuid FOR UPDATE`, id).Scan(&createdBy, &scopeJSON, &start, &end, &fingerprint, &previewJSON, &expires, &confirmedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.New(404, "PROFIT_PREVIEW_NOT_FOUND", "Profit preview was not found")
	}
	if err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	if createdBy != actor {
		return nil, infraerrors.New(403, "PROFIT_PREVIEW_FORBIDDEN", "This preview belongs to another administrator")
	}
	var scope usagestats.ProfitRecalculationScope
	var preview usagestats.ProfitRecalculationPreview
	if err := json.Unmarshal(scopeJSON, &scope); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(previewJSON, &preview); err != nil {
		return nil, err
	}
	if confirmedAt.Valid {
		preview.Confirmed = true
		confirmed := confirmedAt.Time.UTC()
		preview.ConfirmedAt = &confirmed
		return &preview, nil // a retry returns the original result without writing again
	}
	if !expires.After(time.Now().UTC()) {
		return nil, profitRecalculationConflict("Preview expired; calculate a new preview before confirming")
	}
	input := usagestats.ProfitRecalculationInput{Scope: scope, StartTime: start, EndTime: end, CreatedBy: actor}
	items, err := loadProfitRecalculationItems(ctx, tx, input, true)
	if err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	_, currentFingerprint, err := summarizeProfitRecalculation(input, items)
	if err != nil {
		return nil, err
	}
	if fingerprint != currentFingerprint {
		return nil, profitRecalculationConflict("Consumption or costs changed since preview; preview the scope again")
	}
	// A legacy consumption-based confirmation clears any newer upstream-rate
	// annotation. Read its previous value for the audit only, after validating the
	// unchanged legacy fingerprint; never reinterpret that preview or its hash.
	if scope.RateBasis == "" {
		ids := make([]int64, 0, len(items))
		byID := make(map[int64]int, len(items))
		for i := range items {
			ids = append(ids, items[i].ID)
			byID[items[i].ID] = i
		}
		rows, err := tx.QueryContext(ctx, `SELECT usage_log_id,upstream_multiplier::text FROM usage_profit_costs WHERE usage_log_id=ANY($1::bigint[])`, pq.Array(ids))
		if err != nil {
			return nil, normalizeProfitRecalculationError(err)
		}
		for rows.Next() {
			var id int64
			var previous sql.NullString
			if err := rows.Scan(&id, &previous); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if index, ok := byID[id]; ok {
				items[index].OldOverrideUpstreamMultiplier = nullableProfitString(previous)
			}
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, normalizeProfitRecalculationError(err)
		}
	}
	// Persist in two bounded statements instead of one round trip per usage row.
	// The audit and authoritative costs are committed atomically by this tx.
	audit := make([]map[string]any, 0, len(items))
	for _, item := range items {
		var groupID, oldOverrideCost, oldBatchID, upstreamBase any
		if item.GroupID.Valid {
			groupID = item.GroupID.Int64
		}
		if item.OldOverrideCost.Valid {
			oldOverrideCost = item.OldOverrideCost.String
		}
		if item.OldBatchID.Valid {
			oldBatchID = item.OldBatchID.String
		}
		if item.NewUpstreamMultiplier != nil {
			upstreamBase = item.UpstreamBaseCost
		}
		audit = append(audit, map[string]any{
			"usage_log_id": item.ID, "user_id": item.UserID, "group_id": groupID,
			"usage_created_at": item.CreatedAt, "revenue": item.Revenue,
			"old_cost": item.OldCost, "old_cost_known": item.OldCostKnown,
			"old_override_cost": oldOverrideCost, "old_batch_id": oldBatchID, "new_cost": item.NewCost,
			"upstream_base_cost": upstreamBase, "old_upstream_multiplier": item.OldUpstreamMultiplier,
			"old_override_upstream_multiplier": item.OldOverrideUpstreamMultiplier, "new_upstream_multiplier": item.NewUpstreamMultiplier,
		})
	}
	auditJSON, err := json.Marshal(audit)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO profit_recalculation_items
		(batch_id, usage_log_id, user_id, group_id, usage_created_at, revenue, old_cost, old_cost_known, old_override_cost, old_batch_id, new_cost,
		 upstream_base_cost,old_upstream_multiplier,old_override_upstream_multiplier,new_upstream_multiplier)
		SELECT $1::uuid, x.usage_log_id, x.user_id, x.group_id, x.usage_created_at, x.revenue, x.old_cost, x.old_cost_known, x.old_override_cost, x.old_batch_id, x.new_cost,
		 x.upstream_base_cost,x.old_upstream_multiplier,x.old_override_upstream_multiplier,x.new_upstream_multiplier
		FROM jsonb_to_recordset($2::jsonb) AS x(usage_log_id bigint, user_id bigint, group_id bigint, usage_created_at timestamptz,
		revenue numeric, old_cost numeric, old_cost_known boolean, old_override_cost numeric, old_batch_id uuid, new_cost numeric,
		upstream_base_cost numeric,old_upstream_multiplier numeric,old_override_upstream_multiplier numeric,new_upstream_multiplier numeric)`, id, string(auditJSON))
	if err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO usage_profit_costs (usage_log_id, cost, batch_id,upstream_multiplier)
		SELECT usage_log_id, new_cost, batch_id,new_upstream_multiplier FROM profit_recalculation_items WHERE batch_id = $1::uuid
		ON CONFLICT (usage_log_id) DO UPDATE SET cost = EXCLUDED.cost, batch_id = EXCLUDED.batch_id,
		upstream_multiplier=EXCLUDED.upstream_multiplier, updated_at = CURRENT_TIMESTAMP`, id)
	if err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	// PostgreSQL timestamps have microsecond resolution. Return the exact value
	// that a retry will read, with the same canonical UTC representation.
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := tx.ExecContext(ctx, `UPDATE profit_recalculations SET confirmed_at = $2 WHERE id = $1::uuid AND confirmed_at IS NULL`, id, now); err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, normalizeProfitRecalculationError(err)
	}
	preview.Confirmed = true
	preview.ConfirmedAt = &now
	return &preview, nil
}

func normalizeProfitRecalculationError(err error) error {
	var postgres *pq.Error
	if errors.As(err, &postgres) && (postgres.Code == "40001" || postgres.Code == "40P01") {
		return profitRecalculationConflict("Concurrent accounting change detected; preview the scope again")
	}
	return err
}
