package repository

import (
	"context"
	"database/sql"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func profitGroupID(value int64) *int64 { return &value }

func TestProfitRecalculationGroupSummaryRoundsOncePerUserAndGroup(t *testing.T) {
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "0.5"}}
	items := recalculationTestItems()
	items[0].Revenue = "0.000001"
	items[1].Revenue = "0.000001"
	items[0].OldCost = "0"
	items[1].OldCost = "0"
	preview, _, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, 0.000001, preview.NewCost)
	require.Equal(t, "0.000001", items[0].NewCost)
	require.Equal(t, "0.000000", items[1].NewCost)
	input.Scope.UserID = 0
	input.Scope.GroupID = 0
	input.Scope.GroupRates = append(input.Scope.GroupRates, usagestats.ProfitRecalculationGroupRate{UserID: 11, GroupID: nil, Multiplier: "0.8"})
	items = append(items, profitRecalculationItem{ID: 3, UserID: 11, GroupID: sql.NullInt64{}, Revenue: "10", OldCost: "1", OldCostKnown: true})
	preview, _, err = summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, 8.000001, preview.NewCost)
	require.Equal(t, "8.000000", items[2].NewCost)
}

func TestProfitRecalculationGroupSelectionRejectsEmptyMixedAndDuplicatePairs(t *testing.T) {
	valid := usagestats.ProfitRecalculationGroupRate{UserID: 11, GroupID: profitGroupID(31), Multiplier: "0.5"}
	for _, scope := range []usagestats.ProfitRecalculationScope{
		{GroupRates: []usagestats.ProfitRecalculationGroupRate{}},
		{GroupRates: []usagestats.ProfitRecalculationGroupRate{valid}, Multiplier: "0.5"},
		{GroupRates: []usagestats.ProfitRecalculationGroupRate{valid}, Items: []usagestats.ProfitRecalculationRate{}},
		{GroupRates: []usagestats.ProfitRecalculationGroupRate{valid, valid}},
		{UserID: 12, GroupRates: []usagestats.ProfitRecalculationGroupRate{valid}},
		{GroupID: 32, GroupRates: []usagestats.ProfitRecalculationGroupRate{valid}},
		{GroupRates: []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(0), Multiplier: "0.5"}}},
		{GroupRates: []usagestats.ProfitRecalculationGroupRate{{UserID: 0, Multiplier: "0.5"}}},
	} {
		_, err := selectedProfitRecalculationGroups(scope)
		require.Equal(t, 400, infraerrors.Code(err))
	}
}

func TestProfitRecalculationPostgresGroupTotalsBeforePaginationAndFrozenMembership(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	input.Scope.UserID = 0
	input.Scope.Multiplier = ""
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at)
	 SELECT n,11,21,31,'another-model',1,0.2,'2026-12-01T05:00:00Z' FROM generate_series(100,1100) n`)
	require.NoError(t, err)
	listed, err := repo.ListProfitRecalculationGroups(ctx, input, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), listed.Total)
	require.Len(t, listed.Items, 1)
	row := listed.Items[0]
	require.Equal(t, "11:31", row.GroupKey)
	require.Equal(t, int64(1003), row.RequestCount)
	require.Equal(t, 2001.0, row.Revenue)
	require.Equal(t, "2001.0000000000", row.RevenueExact)
	require.Equal(t, 550.2, row.Cost)
	second, err := repo.ListProfitRecalculationGroups(ctx, input, 2, 1)
	require.NoError(t, err)
	require.Equal(t, "12:31", second.Items[0].GroupKey)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculations`).Scan(&count))
	require.Zero(t, count)
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "0.5"}}
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(1003), preview.MatchedRecords)
	require.Equal(t, 1000.5, preview.NewCost)
	require.Equal(t, int64(1100), preview.Scope.SnapshotMaxID)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Zero(t, count)
	_, err = db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES(10000,11,21,31,'later',9,3,'2026-12-01T06:00:00Z')`)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	var cost float64
	require.NoError(t, db.QueryRow(`SELECT SUM(cost) FROM usage_profit_costs`).Scan(&cost))
	require.Equal(t, 1000.5, cost)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Equal(t, 1003, count)
	var untouched int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs WHERE usage_log_id IN(3,4,5,10000)`).Scan(&untouched))
	require.Zero(t, untouched)
	reloaded, err := repo.ListProfitRecalculationGroups(ctx, usagestats.ProfitRecalculationInput{Scope: usagestats.ProfitRecalculationScope{UserID: 11, GroupID: 31}, CreatedBy: 11, StartTime: input.StartTime, EndTime: input.EndTime}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1004), reloaded.Items[0].RequestCount)
	require.Equal(t, 1003.5, reloaded.Items[0].Cost)
	t.Logf("GROUPED requests=1003 grouped_rows=2 paged_rows=1 selected_cost=%.6f preview_writes=0 saved_rows=%d unselected_writes=%d later_request10000_untouched=true", cost, count, untouched)
}

func TestProfitRecalculationPostgresNullGroupAndTinyAmounts(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	input.Scope.GroupID = 0
	input.Scope.Multiplier = ""
	_, err := db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at)
	 SELECT n,11,21,NULL,'tiny',0.000001,0,'2026-12-01T05:00:00Z' FROM generate_series(200,225) n`)
	require.NoError(t, err)
	listed, err := repo.ListProfitRecalculationGroups(ctx, input, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(3), listed.Total)
	require.Equal(t, "11:null", listed.Items[0].GroupKey)
	require.Nil(t, listed.Items[0].GroupID)
	require.Equal(t, int64(26), listed.Items[0].RequestCount)
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: nil, Multiplier: "0.5"}}
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	require.Equal(t, 0.000013, preview.NewCost)
	require.Equal(t, int64(26), preview.MatchedRecords)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	var saved, negative, untouched int
	var cost float64
	require.NoError(t, db.QueryRow(`SELECT COUNT(*),SUM(cost),COUNT(*) FILTER(WHERE cost<0),COUNT(*) FILTER(WHERE usage_log_id<200) FROM usage_profit_costs`).Scan(&saved, &cost, &negative, &untouched))
	require.Equal(t, 26, saved)
	require.Equal(t, 0.000013, cost)
	require.Zero(t, negative)
	require.Zero(t, untouched)
	t.Logf("NULL_GROUP requests=%d cost=%.6f expected_round_group=0.000013 negatives=%d unselected_writes=%d", saved, cost, negative, untouched)
}

func TestProfitRecalculationPostgresGroupStalePreview(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "0.5"}}
	preview, err := repo.PreviewProfitRecalculation(context.Background(), input)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE usage_logs SET total_cost=141 WHERE id=1`)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(context.Background(), preview.ID, 11)
	require.Equal(t, 409, infraerrors.Code(err))
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Zero(t, count)
}

func TestProfitRecalculationPostgresGroupMissingPairDoesNotPartiallyPreview(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	input := recalculationTestInput()
	input.Scope.UserID = 0
	input.Scope.Multiplier = ""
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "0.5"}, {UserID: 999, GroupID: profitGroupID(31), Multiplier: "0.5"}}
	_, err := repo.PreviewProfitRecalculation(context.Background(), input)
	require.Equal(t, 409, infraerrors.Code(err))
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculations`).Scan(&count))
	require.Zero(t, count)
}
