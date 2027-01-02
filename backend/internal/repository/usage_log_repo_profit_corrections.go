package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type profitCorrectionTotals struct {
	userID, snapshotMaxID, requests     int64
	groupID                             *int64
	revenue, baseCost, oldCost, newCost decimal.Decimal
	baseKnown, costKnown                bool
	multiplier                          decimal.Decimal
}

// SaveProfitCorrections is the sole write for the grouped analysis editor.
// It reads database aggregates and writes at most 100 immutable scoped rules,
// irrespective of how many original requests the selected groups contain.
func (r *usageLogRepository) SaveProfitCorrections(ctx context.Context, input usagestats.ProfitCorrectionSaveInput) (*usagestats.ProfitCorrectionSaveResult, error) {
	request := input.Request
	input.Scope = request.Scope
	if input.CreatedBy <= 0 {
		return nil, infraerrors.Unauthorized("UNAUTHORIZED", "Administrator identity required")
	}
	id, err := uuid.Parse(request.RequestID)
	if err != nil || id == uuid.Nil || len(request.RequestID) != 36 || !input.StartTime.Before(input.EndTime) || (input.Scope.UserID <= 0 && input.Scope.GroupID <= 0) || input.Scope.RateBasis != "upstream" || input.Scope.Items != nil || input.Scope.SnapshotMaxID != 0 || strings.TrimSpace(input.Scope.Multiplier) != "" || len(input.Scope.GroupRates) == 0 || len(input.Scope.GroupRates) > 100 || len(request.ExpectedGroups) != len(input.Scope.GroupRates) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "A bounded scope, request ID and selected customer/group snapshots are required")
	}
	// New effective-time scopes persist a time rule, not a query snapshot. The
	// displayed snapshot still protects the confirmation amounts against races.
	var ruleEnd any = input.EndTime
	appliesToFuture := input.Scope.StartAt != ""
	if appliesToFuture {
		start, parseErr := time.Parse(time.RFC3339, input.Scope.StartAt)
		if parseErr != nil || start.Nanosecond() != 0 || !start.Equal(input.StartTime) || input.Scope.StartDate != "" || input.Scope.EndDate != "" {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "Invalid effective start instant")
		}
		if input.Scope.Ongoing {
			if input.Scope.EndAt != "" {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "Ongoing rules cannot have an ending instant")
			}
			ruleEnd = nil
		} else {
			end, parseErr := time.Parse(time.RFC3339, input.Scope.EndAt)
			if parseErr != nil || end.Nanosecond() != 0 || !end.Equal(input.EndTime) {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "Invalid effective ending instant")
			}
		}
	} else if input.Scope.EndAt != "" || input.Scope.Ongoing {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "Effective-time rules require a starting instant")
	}
	rates := make(map[string]decimal.Decimal, len(input.Scope.GroupRates))
	for _, group := range input.Scope.GroupRates {
		key := profitRecalculationGroupKey(group.UserID, group.GroupID)
		if _, exists := rates[key]; exists {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Repeated selected pair")
		}
		if group.UserID <= 0 || group.UserID > 9007199254740991 || (group.GroupID != nil && (*group.GroupID <= 0 || *group.GroupID > 9007199254740991)) || (input.Scope.UserID > 0 && input.Scope.UserID != group.UserID) || (input.Scope.GroupID > 0 && (group.GroupID == nil || input.Scope.GroupID != *group.GroupID)) {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Selected pairs must be within the filter")
		}
		rate, parseErr := parseProfitRecalculationRate(group.Multiplier)
		if parseErr != nil {
			return nil, parseErr
		}
		rates[key] = rate
	}
	expected := make(map[string]usagestats.ProfitCorrectionExpectedGroup, len(request.ExpectedGroups))
	params := []any{input.StartTime, input.EndTime}
	values := make([]string, 0, len(request.ExpectedGroups))
	for _, group := range request.ExpectedGroups {
		key := profitRecalculationGroupKey(group.UserID, group.GroupID)
		if _, ok := rates[key]; !ok {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Snapshot is not selected")
		}
		if _, ok := expected[key]; ok || group.SnapshotMaxID <= 0 || group.SnapshotMaxID > 9007199254740991 || group.RequestCount <= 0 || group.RequestCount > 9007199254740991 {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Invalid displayed snapshot")
		}
		for _, raw := range []string{group.Revenue, group.BaseCost, group.Cost} {
			if len(raw) == 0 || len(raw) > 80 || strings.ContainsAny(raw, "eE+-") {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_TOTAL", "Invalid displayed total")
			}
			number, e := decimal.NewFromString(raw)
			if e != nil || number.IsNegative() || number.Exponent() < -40 || number.GreaterThan(decimal.New(1, 30)) {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_TOTAL", "Invalid displayed total")
			}
		}
		expected[key] = group
		values = append(values, fmt.Sprintf("($%d::bigint,$%d::bigint,$%d::bigint)", len(params)+1, len(params)+2, len(params)+3))
		params = append(params, group.UserID, group.GroupID, group.SnapshotMaxID)
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(digest[:])
	db := r.db
	if db == nil {
		db, _ = r.sql.(*sql.DB)
	}
	if db == nil {
		return nil, fmt.Errorf("profit correction persistence requires a transactional database")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Serializes only these small rule-save transactions, never normal requests.
	// READ COMMITTED takes the aggregate snapshot after the predecessor commits.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(7423198605217)`); err != nil {
		return nil, err
	}
	var previousActor int64
	var previousHash, previousResult string
	err = tx.QueryRowContext(ctx, `SELECT created_by,payload_hash,result::text FROM profit_analysis_correction_batches WHERE id=$1::uuid`, request.RequestID).Scan(&previousActor, &previousHash, &previousResult)
	if err == nil {
		if previousActor != input.CreatedBy || previousHash != fingerprint {
			return nil, profitCorrectionConflict("This request ID was already used for a different correction")
		}
		var result usagestats.ProfitCorrectionSaveResult
		if err = json.Unmarshal([]byte(previousResult), &result); err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		return &result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	query := `SELECT ul.user_id,ul.group_id,COUNT(*),MAX(ul.id),SUM(ul.actual_cost)::text,
	 SUM(` + profitPricingBaseSQL("ul") + `)::text,BOOL_AND(` + profitPricingBaseKnownSQL("ul") + `),
	 SUM(` + profitEffectiveCostSQL("ul") + `)::text,BOOL_AND(` + profitEffectiveCostKnownSQL("ul") + `)
	 FROM usage_logs ul JOIN (VALUES ` + strings.Join(values, ",") + `) selected(user_id,group_id,max_id)
	 ON ul.user_id=selected.user_id AND ul.group_id IS NOT DISTINCT FROM selected.group_id AND ul.id<=selected.max_id
	 LEFT JOIN usage_profit_costs pc ON pc.usage_log_id=ul.id ` + profitCorrectionJoinSQL("ul") + `
	 WHERE ul.actual_cost>0 AND ul.created_at >= $1 AND ul.created_at < $2
	 GROUP BY ul.user_id,ul.group_id`
	rows, err := tx.QueryContext(ctx, query, params...)
	if err != nil {
		return nil, err
	}
	totals := make([]profitCorrectionTotals, 0, len(expected))
	for rows.Next() {
		var item profitCorrectionTotals
		var group sql.NullInt64
		var revenue, base, cost string
		if err = rows.Scan(&item.userID, &group, &item.requests, &item.snapshotMaxID, &revenue, &base, &item.baseKnown, &cost, &item.costKnown); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if group.Valid {
			copy := group.Int64
			item.groupID = &copy
		}
		key := profitRecalculationGroupKey(item.userID, item.groupID)
		want, ok := expected[key]
		if !ok {
			_ = rows.Close()
			return nil, profitCorrectionConflict("Selected pairs changed; query the list again")
		}
		if !item.baseKnown {
			_ = rows.Close()
			return nil, infraerrors.BadRequest("UNKNOWN_PROFIT_UPSTREAM_BASE", "Some selected requests have no known account billing base")
		}
		if !item.costKnown {
			_ = rows.Close()
			return nil, profitCorrectionConflict("Some selected costs are unknown; query the list again")
		}
		item.revenue, err = decimal.NewFromString(revenue)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		item.baseCost, err = decimal.NewFromString(base)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		item.oldCost, err = decimal.NewFromString(cost)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		wantRevenue, _ := decimal.NewFromString(want.Revenue)
		wantBase, _ := decimal.NewFromString(want.BaseCost)
		wantCost, _ := decimal.NewFromString(want.Cost)
		if item.requests != want.RequestCount || item.snapshotMaxID != want.SnapshotMaxID || !item.revenue.Equal(wantRevenue) || !item.baseCost.Equal(wantBase) || !item.oldCost.Equal(wantCost) {
			_ = rows.Close()
			return nil, profitCorrectionConflict("Displayed totals changed; query the list again before saving")
		}
		item.multiplier = rates[key]
		item.newCost = item.baseCost.Mul(item.multiplier)
		totals = append(totals, item)
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if len(totals) != len(expected) {
		return nil, profitCorrectionConflict("Some selected groups no longer exist; query the list again")
	}
	result := &usagestats.ProfitCorrectionSaveResult{RequestID: request.RequestID, SavedGroups: len(totals)}
	newCost, totalRevenue := decimal.Zero, decimal.Zero
	for _, item := range totals {
		result.MatchedRecords += item.requests
		newCost = newCost.Add(item.newCost)
		totalRevenue = totalRevenue.Add(item.revenue)
	}
	result.NewCost = newCost.StringFixed(6)
	result.NewProfit = totalRevenue.Sub(newCost).StringFixed(6)
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO profit_analysis_correction_batches(id,created_by,payload_hash,result) VALUES($1::uuid,$2,$3,$4::jsonb)`, request.RequestID, input.CreatedBy, fingerprint, string(encoded)); err != nil {
		return nil, err
	}
	for _, item := range totals {
		_, err = tx.ExecContext(ctx, `INSERT INTO profit_analysis_corrections(batch_id,user_id,group_id,start_time,end_time,snapshot_max_id,multiplier,request_count,revenue,base_cost,old_cost,new_cost,applies_to_future)
		 VALUES($1::uuid,$2,$3,$4,$5,$6,$7::numeric,$8,$9::numeric,$10::numeric,$11::numeric,$12::numeric,$13)`, request.RequestID, item.userID, item.groupID, input.StartTime, ruleEnd, item.snapshotMaxID, item.multiplier.String(), item.requests, item.revenue.String(), item.baseCost.String(), item.oldCost.String(), item.newCost.String(), appliesToFuture)
		if err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func profitCorrectionConflict(message string) error {
	return infraerrors.Conflict("PROFIT_CORRECTION_CONFLICT", message)
}
