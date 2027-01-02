package repository

import (
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func effectiveTimeProfitInput(t *testing.T, start, end string) usagestats.ProfitRecalculationInput {
	t.Helper()
	input := recalculationTestInput()
	input.Scope.StartDate, input.Scope.EndDate, input.Scope.Multiplier = "", "", ""
	parsed, err := time.Parse(time.RFC3339, start)
	require.NoError(t, err)
	input.StartTime = parsed.UTC()
	input.Scope.StartAt = input.StartTime.Format(time.RFC3339)
	input.Scope.Ongoing = end == ""
	// Keep the repository fixture deterministic; service tests separately verify
	// that the production ongoing list boundary is the current server instant.
	input.EndTime = input.StartTime.AddDate(1, 0, 0)
	if end != "" {
		parsed, err = time.Parse(time.RFC3339, end)
		require.NoError(t, err)
		input.EndTime = parsed.UTC()
		input.Scope.EndAt = input.EndTime.Format(time.RFC3339)
	}
	return input
}

func effectiveTimeProfitCosts(t *testing.T, db *sql.DB) map[int64]string {
	t.Helper()
	rows, err := db.Query(`SELECT ul.id,(` + profitEffectiveCostSQL("ul") + `)::text
	 FROM usage_logs ul LEFT JOIN usage_profit_costs pc ON pc.usage_log_id=ul.id ` + profitCorrectionJoinSQL("ul") + ` ORDER BY ul.id`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	costs := map[int64]string{}
	for rows.Next() {
		var id int64
		var cost string
		require.NoError(t, rows.Scan(&id, &cost))
		costs[id] = cost
	}
	require.NoError(t, rows.Err())
	return costs
}

func TestProfitCorrectionPostgresEffectiveTimeOngoingStartsAtSecondIncludesFutureUsage(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	// One instant before start must retain its original cost; an offset spelling
	// of exactly the starting instant must use the new rate.
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES
	 (90,11,21,31,'before',10,3,'2026-12-01T00:00:00Z'),
	 (91,11,21,31,'boundary',10,3,'2026-12-01T08:00:01+08:00')`)
	require.NoError(t, err)
	input := effectiveTimeProfitInput(t, "2026-12-01T08:00:01+08:00", "")
	request := displayedProfitCorrection(t, repo, input, "2.45")
	before := profitCorrectionOriginalState(t, db)
	result, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, before, profitCorrectionOriginalState(t, db), "saving a future rule cannot change any original request, price, balance or account setting")
	var ongoing, future bool
	require.NoError(t, db.QueryRow(`SELECT end_time IS NULL,applies_to_future FROM profit_analysis_corrections`).Scan(&ongoing, &future))
	require.True(t, ongoing)
	require.True(t, future)
	again, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, result, again)

	// The larger ID and later timestamp are not part of the confirmation sample,
	// but must still follow the saved ongoing rule in profit analysis.
	_, err = db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES
	 (1000,11,21,31,'future',10,3,'2030-01-02T00:00:00Z'),
	 (1001,12,21,31,'other-user',10,3,'2030-01-02T00:00:00Z'),
	 (1002,11,21,32,'other-group',10,3,'2030-01-02T00:00:00Z')`)
	require.NoError(t, err)
	rowsBeforeRead := profitCorrectionOriginalState(t, db)
	costs := effectiveTimeProfitCosts(t, db)
	require.InDelta(t, 3, decimalCost(t, costs[90]), 1e-12)
	require.InDelta(t, 7.35, decimalCost(t, costs[91]), 1e-12)
	require.InDelta(t, 7.35, decimalCost(t, costs[1000]), 1e-12)
	require.InDelta(t, 3, decimalCost(t, costs[1001]), 1e-12)
	require.InDelta(t, 3, decimalCost(t, costs[1002]), 1e-12)
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC), EndTime: time.Date(2030, 1, 3, 0, 0, 0, 0, time.UTC), Timezone: "UTC", UserID: 11, GroupID: 31})
	require.NoError(t, err)
	require.InDelta(t, 7.35, report.Summary.EstimatedCost, 1e-12)
	require.InDelta(t, 2.65, report.Summary.Profit, 1e-12)
	require.Equal(t, rowsBeforeRead, profitCorrectionOriginalState(t, db))
	t.Log("EFFECTIVE_TIME start=2026-12-01T00:00:01Z end=null future=true cost_before_start=3 cost_at_start=7.35 future_larger_id_cost=7.35 other_user_cost=3 other_group_cost=3 original_rows_unchanged=true idempotent=true")
}

func decimalCost(t *testing.T, raw string) float64 {
	t.Helper()
	value, err := strconv.ParseFloat(raw, 64)
	require.NoError(t, err)
	return value
}

func TestProfitCorrectionPostgresEffectiveTimeBoundedExclusiveEndAndLatestOverlap(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES
	 (90,11,21,31,'before',10,3,'2026-12-01T01:00:00Z'),
	 (91,11,21,31,'start',10,3,'2026-12-01T01:00:01Z'),
	 (92,11,21,31,'last',10,3,'2026-12-01T01:00:02Z'),
	 (93,11,21,31,'end',10,3,'2026-12-01T01:00:03Z')`)
	require.NoError(t, err)
	input := effectiveTimeProfitInput(t, "2026-12-01T09:00:01+08:00", "2026-12-01T09:00:03+08:00")
	request := displayedProfitCorrection(t, repo, input, "2")
	require.Equal(t, int64(2), request.Request.ExpectedGroups[0].RequestCount)
	before := profitCorrectionOriginalState(t, db)
	_, err = repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, before, profitCorrectionOriginalState(t, db))
	_, err = db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES
	 (1000,11,21,31,'late-arriving-in-range',10,3,'2026-12-01T01:00:02Z')`)
	require.NoError(t, err)
	costs := effectiveTimeProfitCosts(t, db)
	require.InDelta(t, 3, decimalCost(t, costs[90]), 1e-12)
	require.InDelta(t, 6, decimalCost(t, costs[91]), 1e-12)
	require.InDelta(t, 6, decimalCost(t, costs[92]), 1e-12)
	require.InDelta(t, 3, decimalCost(t, costs[93]), 1e-12)
	require.InDelta(t, 6, decimalCost(t, costs[1000]), 1e-12)
	secondInput := effectiveTimeProfitInput(t, "2026-12-01T01:00:02Z", "2026-12-01T01:00:04Z")
	second := displayedProfitCorrection(t, repo, secondInput, "0.5")
	_, err = repo.SaveProfitCorrections(ctx, second)
	require.NoError(t, err)
	costs = effectiveTimeProfitCosts(t, db)
	require.InDelta(t, 6, decimalCost(t, costs[91]), 1e-12, "non-overlap still first rule")
	require.InDelta(t, 1.5, decimalCost(t, costs[92]), 1e-12, "latest rule replaces overlapping cost, never stacks deltas")
	require.InDelta(t, 1.5, decimalCost(t, costs[93]), 1e-12)
	require.InDelta(t, 1.5, decimalCost(t, costs[1000]), 1e-12)
	t.Log("EFFECTIVE_TIME bounded=[01:00:01,01:00:03) before_cost=3 start_cost=6 end_cost=3 late_larger_id_inside_cost=6 latest_overlap_cost=1.5 offset_equivalent=true")
}

func TestProfitCorrectionPostgresEffectiveTimeLegacySnapshotCompatibilityAndUnknownBase(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	legacy := displayedProfitCorrection(t, repo, recalculationTestInput(), "2")
	_, err := repo.SaveProfitCorrections(ctx, legacy)
	require.NoError(t, err)
	var future bool
	require.NoError(t, db.QueryRow(`SELECT applies_to_future FROM profit_analysis_corrections`).Scan(&future))
	require.False(t, future)
	_, err = db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES(1000,11,21,31,'legacy-new',10,3,'2026-12-01T03:00:00Z')`)
	require.NoError(t, err)
	require.InDelta(t, 3, decimalCost(t, effectiveTimeProfitCosts(t, db)[1000]), 1e-12)
	input := effectiveTimeProfitInput(t, "2026-12-01T00:00:01Z", "")
	request := displayedProfitCorrection(t, repo, input, "2.45")
	_, err = db.Exec(`UPDATE usage_logs SET billing_mode='image',image_count=1,account_stats_cost=NULL WHERE id=1000`)
	require.NoError(t, err)
	_, err = repo.SaveProfitCorrections(ctx, request)
	require.Equal(t, 400, infraerrors.Code(err))
	var rules int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_corrections`).Scan(&rules))
	require.Equal(t, 1, rules, "invalid new rule cannot overwrite or append to legacy rule")
	t.Log("EFFECTIVE_TIME legacy_future=false legacy_new_request_cost=3 unknown_base_status=400 new_rule_writes=0")
}
