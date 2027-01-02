package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestProfitCorrectionRuleCellsPreserveWindowAndFutureSemantics(t *testing.T) {
	join := profitCorrectionJoinSQL("ul", "$1::timestamptz", "$2::timestamptz")
	require.Contains(t, join, "candidate_rules AS MATERIALIZED")
	require.Equal(t, 1, strings.Count(join, "FROM profit_analysis_corrections"))
	require.Contains(t, join, "WHERE start_time<$2::timestamptz AND (end_time IS NULL OR end_time>$1::timestamptz)")
	require.Contains(t, join, "pcr.group_id IS NOT DISTINCT FROM ul.group_id")
	require.Contains(t, join, "ul.created_at>=pcr.start_time AND ul.created_at<pcr.end_time")
	require.Contains(t, join, "CASE WHEN applies_to_future THEN 9223372036854775807::bigint ELSE snapshot_max_id END")
	require.Contains(t, join, "ORDER BY r.id DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING")
	require.Contains(t, join, "after_id<through_id")
	require.Contains(t, join, "ul.id>pcr.after_id AND ul.id<=pcr.through_id")
	require.NotContains(t, join, "LATERAL")
	require.NotContains(t, join, "generate_subscripts")
	// Direct rule-read probes may intentionally have no report-window arguments.
	require.NotContains(t, profitCorrectionJoinSQL("ul"), "$1")
	require.Contains(t, profitCorrectionJoinSQL("ul"), "'infinity'::timestamptz")
}

func TestProfitCorrectionFutureOngoingQueriesReturnEmptyWithoutDatabase(t *testing.T) {
	input := recalculationTestInput()
	input.Scope.StartDate, input.Scope.EndDate = "", ""
	input.Scope.StartAt, input.Scope.Ongoing = "2099-01-01T00:00:01Z", true
	input.StartTime = time.Date(2099, 1, 1, 0, 0, 1, 0, time.UTC)
	input.EndTime = time.Date(2098, 12, 31, 0, 0, 0, 0, time.UTC)
	repo := &usageLogRepository{}
	groups, err := repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Empty(t, groups.Items)
	require.NotNil(t, groups.Items)
	require.Zero(t, groups.Total)
	details, err := repo.ListProfitRecalculationDetails(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Empty(t, details.Items)
	require.NotNil(t, details.Items)
	input.Scope.StartAt, input.Scope.Ongoing = "", false
	_, err = repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.Error(t, err)
}

// Seed only immutable rules to test every read path independently of the save
// endpoint's validation and transaction tests.
func seedProfitCorrectionReadRule(t *testing.T, db *sql.DB, user int64, group *int64, start, end time.Time, maxID int64, multiplier string) {
	t.Helper()
	id := uuid.NewString()
	_, err := db.Exec(`INSERT INTO profit_analysis_correction_batches(id,created_by,payload_hash,result) VALUES($1::uuid,11,'read-fixture','{}')`, id)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO profit_analysis_corrections(batch_id,user_id,group_id,start_time,end_time,snapshot_max_id,multiplier,request_count,revenue,base_cost,old_cost,new_cost)
	 VALUES($1::uuid,$2,$3,$4,$5,$6,$7::numeric,1,0,0,0,0)`, id, user, group, start, end, maxID, multiplier)
	require.NoError(t, err)
}

func TestProfitRecalculationPostgresCorrectionOverlayAllProfitReadDimensions(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	_, err := db.Exec(`UPDATE accounts SET rate_multiplier=2.6`)
	require.NoError(t, err)
	seedProfitCorrectionReadRule(t, db, 11, profitGroupID(31), input.StartTime, input.EndTime, 2, "2")
	filters := usagestats.ProfitAnalysisFilters{StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31}
	report, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 1000.0, report.Summary.Revenue)
	require.Equal(t, 700.0, report.Summary.EstimatedCost)
	require.Equal(t, 300.0, report.Summary.Profit)
	require.Len(t, report.Daily, 1)
	require.Equal(t, 700.0, report.Daily[0].EstimatedCost)
	require.Len(t, report.Accounts, 2)
	accountCosts := map[int64]float64{}
	for _, row := range report.Accounts {
		accountCosts[row.AccountID] = row.EstimatedCost
	}
	require.Equal(t, map[int64]float64{21: 280, 22: 420}, accountCosts)
	require.Len(t, report.Users, 1)
	require.Equal(t, 700.0, report.Users[0].EstimatedCost)
	require.Len(t, report.Groups, 1)
	require.Equal(t, 700.0, report.Groups[0].EstimatedCost)
	modelCosts := map[string]float64{}
	for _, row := range report.Models {
		modelCosts[row.Model] = row.EstimatedCost
	}
	require.Equal(t, map[string]float64{"model-a": 280, "model-b": 420}, modelCosts)
	filters.AccountID = 21
	accountOnly, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 280.0, accountOnly.Summary.EstimatedCost)
	filters.AccountID, filters.Model = 0, "model-b"
	modelOnly, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 420.0, modelOnly.Summary.EstimatedCost)
	listed, err := repo.ListProfitRecalculationGroups(ctx, input, 1, 20)
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)
	row := listed.Items[0]
	require.Equal(t, int64(2), row.SnapshotMaxID)
	require.Equal(t, 700.0, row.Cost)
	cost, err := decimal.NewFromString(row.CostExact)
	require.NoError(t, err)
	require.True(t, cost.Equal(decimal.NewFromInt(700)))
	require.Equal(t, "override", row.UpstreamRateSource)
	require.Equal(t, "2", *row.UpstreamMultiplierMin)
	details, err := repo.ListProfitRecalculationDetails(ctx, input, 1, 20)
	require.NoError(t, err)
	require.Len(t, details.Items, 2)
	require.Equal(t, 420.0, details.Items[0].Cost)
	require.Equal(t, 280.0, details.Items[1].Cost)
	var originalCost float64
	var perRequestWrites int
	require.NoError(t, db.QueryRow(`SELECT SUM(total_cost) FROM usage_logs WHERE id IN(1,2)`).Scan(&originalCost))
	require.Equal(t, 350.0, originalCost)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&perRequestWrites))
	require.Zero(t, perRequestWrites)
	t.Log("CORRECTION_READS summary=daily=users=groups=700 accounts=280+420 models=280+420 details=420+280 original_cost=350 request_cost_writes=0")
}

func TestProfitRecalculationPostgresCorrectionOverlayOverlapSnapshotAndNullGroup(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	noon := input.StartTime.Add(90 * time.Minute)
	seedProfitCorrectionReadRule(t, db, 11, profitGroupID(31), input.StartTime, input.EndTime, 2, "2")
	seedProfitCorrectionReadRule(t, db, 11, profitGroupID(31), noon, input.EndTime, 2, "3")
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES
	 (100,11,21,31,'new-after-confirm',10,5,'2026-12-01T01:30:00Z'),
	 (101,11,21,NULL,'null-group',20,4,'2026-12-01T05:00:00Z')`)
	require.NoError(t, err)
	seedProfitCorrectionReadRule(t, db, 11, nil, input.StartTime, input.EndTime, 101, "0.5")
	filters := usagestats.ProfitAnalysisFilters{StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31}
	report, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	// Overlap replaces the original rule only for id2; id100 was not present at
	// confirmation despite falling inside the same date range.
	require.Equal(t, 915.0, report.Summary.EstimatedCost) // 140*2+210*3+5
	require.Equal(t, 95.0, report.Summary.Profit)
	filters.EndTime = noon
	firstHalf, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 280.0, firstHalf.Summary.EstimatedCost)
	filters.StartTime, filters.EndTime = noon, input.EndTime
	secondHalf, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 635.0, secondHalf.Summary.EstimatedCost)
	input.Scope.GroupID = 0
	listed, err := repo.ListProfitRecalculationGroups(ctx, input, 1, 20)
	require.NoError(t, err)
	byGroup := map[string]usagestats.ProfitRecalculationGroup{}
	for _, row := range listed.Items {
		byGroup[row.GroupKey] = row
	}
	require.Equal(t, 2.0, byGroup["11:null"].Cost)
	require.Equal(t, 100.0, byGroup["11:32"].Cost)
	require.Equal(t, 915.0, byGroup["11:31"].Cost)
	require.Equal(t, "mixed", byGroup["11:31"].UpstreamRateSource)
	require.Equal(t, int64(3), byGroup["11:31"].UpstreamMultiplierCount)
	t.Log("CORRECTION_OVERLAP old_nonoverlap=280 latest_overlap=630 later_request_original=5 null_group=2 unselected_group_original=100")
}

func TestProfitRecalculationPostgresCorrectionOverlayDoesNotInventImageBase(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	input := recalculationTestInput()
	_, err := db.Exec(`UPDATE usage_logs SET billing_mode='image',image_count=2,account_stats_cost=NULL WHERE id=1`)
	require.NoError(t, err)
	// Even a persisted rule cannot turn customer pricing into an unknown image
	// account base. Production saves reject this scope before inserting rules.
	seedProfitCorrectionReadRule(t, db, 11, profitGroupID(31), input.StartTime, input.EndTime, 2, "2")
	filters := usagestats.ProfitAnalysisFilters{StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31}
	report, err := repo.GetProfitAnalysis(context.Background(), filters)
	require.NoError(t, err)
	require.Equal(t, int64(1), report.Summary.UnpricedImageRequests)
	require.Equal(t, 420.0, report.Summary.EstimatedCost)
	require.Equal(t, 180.0, report.Summary.Profit)
	listed, err := repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.False(t, listed.Items[0].UpstreamBaseKnown)
	require.False(t, listed.Items[0].CostKnown)
	require.Equal(t, 420.0, listed.Items[0].Cost)
}
