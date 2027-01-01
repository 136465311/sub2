package repository

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func displayedProfitCorrection(t *testing.T, repo *usageLogRepository, input usagestats.ProfitRecalculationInput, rate string) usagestats.ProfitCorrectionSaveInput {
	t.Helper()
	input.Scope.Multiplier = ""
	input.Scope.RateBasis = ""
	input.Scope.GroupRates = nil
	rows, err := repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Len(t, rows.Items, 1)
	row := rows.Items[0]
	input.Scope.RateBasis = "upstream"
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: row.UserID, GroupID: row.GroupID, Multiplier: rate}}
	return usagestats.ProfitCorrectionSaveInput{ProfitRecalculationInput: input, Request: usagestats.ProfitCorrectionSaveRequest{RequestID: uuid.NewString(), Scope: input.Scope, ExpectedGroups: []usagestats.ProfitCorrectionExpectedGroup{{UserID: row.UserID, GroupID: row.GroupID, SnapshotMaxID: row.SnapshotMaxID, RequestCount: row.RequestCount, Revenue: row.RevenueExact, BaseCost: row.UpstreamBaseCostExact, Cost: row.CostExact}}}}
}
func profitCorrectionOriginalState(t *testing.T, db *sql.DB) string {
	t.Helper()
	var value string
	require.NoError(t, db.QueryRow(`SELECT jsonb_build_object(
	 'usage',(SELECT md5(string_agg(md5(row_to_json(ul)::text),'' ORDER BY id)) FROM usage_logs ul),
	 'accounts',(SELECT jsonb_agg(a ORDER BY id) FROM accounts a),
	 'users',(SELECT jsonb_agg(u ORDER BY id) FROM users u),
	 'prices',(SELECT md5(string_agg(row_to_json(p)::text,'' ORDER BY usage_log_id)) FROM usage_profit_costs p),
	 'items',(SELECT md5(string_agg(row_to_json(p)::text,'' ORDER BY batch_id,usage_log_id)) FROM profit_recalculation_items p),
	 'previews',(SELECT md5(string_agg(row_to_json(p)::text,'' ORDER BY id)) FROM profit_recalculations p))::text`).Scan(&value))
	return value
}
func TestProfitCorrectionPostgresLargeGroupOneRuleNoOriginalPriceWrites(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) SELECT n,11,21,31,'bulk-model',1,0.2,'2026-12-01T05:00:00Z' FROM generate_series(100,162514) n`)
	require.NoError(t, err)
	request := displayedProfitCorrection(t, repo, recalculationTestInput(), "2.45")
	require.Equal(t, int64(162417), request.Request.ExpectedGroups[0].RequestCount)
	before := profitCorrectionOriginalState(t, db)
	var rules int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_corrections`).Scan(&rules))
	require.Zero(t, rules)
	result, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, 1, result.SavedGroups)
	require.Equal(t, int64(162417), result.MatchedRecords)
	require.Equal(t, "80440.850000", result.NewCost)
	require.Equal(t, "82974.150000", result.NewProfit)
	require.Equal(t, before, profitCorrectionOriginalState(t, db), "all original requests, balances, settings and per-request overrides must stay unchanged")
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_corrections`).Scan(&rules))
	require.Equal(t, 1, rules)
	again, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, result, again)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_corrections`).Scan(&rules))
	require.Equal(t, 1, rules)
	request.Request.Scope.GroupRates[0].Multiplier = "2.4"
	_, err = repo.SaveProfitCorrections(ctx, request)
	require.Equal(t, 409, infraerrors.Code(err))
	filters := usagestats.ProfitAnalysisFilters{StartTime: request.StartTime, EndTime: request.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31}
	report, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.InDelta(t, 80440.85, report.Summary.EstimatedCost, 0.000001)
	require.Equal(t, int64(162417), report.Summary.Requests)
	var batches, priceRows, auditRows int
	require.NoError(t, db.QueryRow(`SELECT (SELECT COUNT(*) FROM profit_analysis_correction_batches),(SELECT COUNT(*) FROM usage_profit_costs),(SELECT COUNT(*) FROM profit_recalculation_items)`).Scan(&batches, &priceRows, &auditRows))
	t.Logf(`DIRECT_SAVE={"request_count":%d,"rules_batches":%d,"rules_rows":%d,"per_request_cost_rows":%d,"audit_rows":%d,"original_prices_hash_unchanged":true,"account_settings_unchanged":true,"user_balances_unchanged":true,"preview_required":false,"overview_cost":"%s","new_profit":"%s","idempotent":true}`, result.MatchedRecords, batches, rules, priceRows, auditRows, result.NewCost, result.NewProfit)
}

func TestProfitCorrectionPostgresPreservesExistingPerRequestOverridesAndAudit(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	scope := recalculationTestInput()
	preview, err := repo.PreviewProfitRecalculation(ctx, scope)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, scope.CreatedBy)
	require.NoError(t, err)
	var legacyCost string
	require.NoError(t, db.QueryRow(`SELECT SUM(cost)::text FROM usage_profit_costs`).Scan(&legacyCost))
	require.Equal(t, "600.000000", legacyCost)
	request := displayedProfitCorrection(t, repo, scope, "2")
	before := profitCorrectionOriginalState(t, db)
	result, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "700.000000", result.NewCost)
	require.Equal(t, before, profitCorrectionOriginalState(t, db))
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: scope.StartTime, EndTime: scope.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31})
	require.NoError(t, err)
	require.Equal(t, 700.0, report.Summary.EstimatedCost)
	require.NoError(t, db.QueryRow(`SELECT SUM(cost)::text FROM usage_profit_costs`).Scan(&legacyCost))
	require.Equal(t, "600.000000", legacyCost)
	t.Log("DIRECT_SAVE legacy_override_rows=2 legacy_cost=600 legacy_override_and_audit_hash_unchanged=true effective_analysis_cost=700")
}
func TestProfitCorrectionPostgresOverlapLatestRuleAndSubrangeConsistency(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	scope := recalculationTestInput()
	scope.Scope.EndDate = "2026-12-02"
	scope.EndTime = scope.EndTime.AddDate(0, 0, 1)
	first := displayedProfitCorrection(t, repo, scope, "0.5")
	_, err := repo.SaveProfitCorrections(ctx, first)
	require.NoError(t, err)
	secondScope := scope
	secondScope.Scope.StartDate = "2026-12-02"
	secondScope.StartTime = scope.StartTime.AddDate(0, 0, 1)
	second := displayedProfitCorrection(t, repo, secondScope, "2")
	_, err = repo.SaveProfitCorrections(ctx, second)
	require.NoError(t, err)
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: scope.StartTime, EndTime: scope.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31})
	require.NoError(t, err)
	require.Equal(t, 215.0, report.Summary.EstimatedCost)
	require.Len(t, report.Daily, 2)
	require.Equal(t, 175.0, report.Daily[0].EstimatedCost)
	require.Equal(t, 40.0, report.Daily[1].EstimatedCost)
	day, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: secondScope.StartTime, EndTime: secondScope.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31})
	require.NoError(t, err)
	require.Equal(t, 40.0, day.Summary.EstimatedCost)
	other, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: scope.StartTime, EndTime: scope.EndTime, Timezone: "UTC", UserID: 12, GroupID: 31})
	require.NoError(t, err)
	require.Equal(t, 100.0, other.Summary.EstimatedCost)
	t.Log("DIRECT_SAVE overlap=latest_rule_only first_day_cost=175 second_day_cost=40 combined_cost=215 unselected_user_cost=100")
}
func TestProfitCorrectionPostgresSnapshotExcludesNewRequestsAndStaleTotalsFail(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	scope := recalculationTestInput()
	request := displayedProfitCorrection(t, repo, scope, "2")
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES(10000,11,21,31,'future',9,3,'2026-12-01T06:00:00Z')`)
	require.NoError(t, err)
	result, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.MatchedRecords)
	require.Equal(t, "700.000000", result.NewCost)
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: scope.StartTime, EndTime: scope.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31})
	require.NoError(t, err)
	require.Equal(t, 703.0, report.Summary.EstimatedCost)
	stale := displayedProfitCorrection(t, repo, scope, "3")
	_, err = db.Exec(`UPDATE usage_logs SET account_stats_cost=141 WHERE id=1`)
	require.NoError(t, err)
	_, err = repo.SaveProfitCorrections(ctx, stale)
	require.Equal(t, 409, infraerrors.Code(err))
	var rules int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_corrections`).Scan(&rules))
	require.Equal(t, 1, rules)
	t.Log("DIRECT_SAVE snapshot_existing_requests=2 future_request_cost_unchanged=3 stale_status=409 stale_rule_writes=0")
}
func TestProfitCorrectionPostgresUnknownBaseAndAtomicFailureNoWrites(t *testing.T) {
	for _, unknown := range []bool{true, false} {
		t.Run(fmt.Sprint("unknown=", unknown), func(t *testing.T) {
			db := newProfitRecalculationPostgresFixture(t)
			repo := &usageLogRepository{sql: db, db: db}
			request := displayedProfitCorrection(t, repo, recalculationTestInput(), "2")
			if unknown {
				_, err := db.Exec(`UPDATE usage_logs SET billing_mode='image',image_count=1,account_stats_cost=NULL WHERE id=1`)
				require.NoError(t, err)
			} else {
				_, err := db.Exec(`CREATE FUNCTION reject_profit_rule() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture rule failure'; END; $$;CREATE TRIGGER fail_profit_rule BEFORE INSERT ON profit_analysis_corrections FOR EACH ROW EXECUTE FUNCTION reject_profit_rule()`)
				require.NoError(t, err)
			}
			before := profitCorrectionOriginalState(t, db)
			_, err := repo.SaveProfitCorrections(context.Background(), request)
			require.Error(t, err)
			if unknown {
				require.Equal(t, 400, infraerrors.Code(err))
				require.Equal(t, "UNKNOWN_PROFIT_UPSTREAM_BASE", infraerrors.Reason(err))
			}
			require.Equal(t, before, profitCorrectionOriginalState(t, db))
			var rows int
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_correction_batches`).Scan(&rows))
			require.Zero(t, rows)
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_analysis_corrections`).Scan(&rows))
			require.Zero(t, rows)
		})
	}
}

func TestProfitCorrectionPostgresUngroupedZeroMultiplier(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES(6,11,21,NULL,'ungrouped',10,3,'2026-12-03T01:00:00Z')`)
	require.NoError(t, err)
	scope := recalculationTestInput()
	scope.StartTime = scope.StartTime.AddDate(0, 0, 2)
	scope.EndTime = scope.EndTime.AddDate(0, 0, 2)
	scope.Scope.StartDate = "2026-12-03"
	scope.Scope.EndDate = "2026-12-03"
	scope.Scope.GroupID = 0
	request := displayedProfitCorrection(t, repo, scope, "0")
	require.Nil(t, request.Request.ExpectedGroups[0].GroupID)
	before := profitCorrectionOriginalState(t, db)
	result, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "0.000000", result.NewCost)
	require.Equal(t, "10.000000", result.NewProfit)
	require.Equal(t, before, profitCorrectionOriginalState(t, db))
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: scope.StartTime, EndTime: scope.EndTime, Timezone: "UTC", UserID: 11})
	require.NoError(t, err)
	require.Equal(t, 0.0, report.Summary.EstimatedCost)
	require.Equal(t, 10.0, report.Summary.Profit)
	t.Log("DIRECT_SAVE ungrouped_pair=null zero_multiplier=0 cost=0 profit=10 original_rows_unchanged=true")
}

func TestProfitCorrectionPostgresRoundsOnlyFinalMoneyNotInputs(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	scope := recalculationTestInput()
	_, err := db.Exec(`UPDATE usage_logs SET actual_cost=0.5000002,total_cost=0.2500003 WHERE id IN(1,2)`)
	require.NoError(t, err)
	request := displayedProfitCorrection(t, repo, scope, "1")
	result, err := repo.SaveProfitCorrections(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "0.500001", result.NewCost)
	require.Equal(t, "0.500000", result.NewProfit)
	var raw string
	require.NoError(t, db.QueryRow(`SELECT new_cost::text FROM profit_analysis_corrections`).Scan(&raw))
	cost, err := decimal.NewFromString(raw)
	require.NoError(t, err)
	require.True(t, cost.Equal(decimal.RequireFromString("0.5000006")), raw)
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: scope.StartTime, EndTime: scope.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31})
	require.NoError(t, err)
	require.InDelta(t, 0.5000006, report.Summary.EstimatedCost, 1e-12)
	require.InDelta(t, 0.4999998, report.Summary.Profit, 1e-12)
	t.Log("DIRECT_SAVE exact_revenue=1.0000004 exact_base=0.5000006 rate=1 displayed_new_cost=0.500001 displayed_new_profit=0.500000 persisted_cost=0.5000006 overview_cost=0.5000006 overview_profit=0.4999998")
}
