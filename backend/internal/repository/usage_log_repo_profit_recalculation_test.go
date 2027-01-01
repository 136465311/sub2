package repository

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func recalculationTestInput() usagestats.ProfitRecalculationInput {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return usagestats.ProfitRecalculationInput{
		Scope:     usagestats.ProfitRecalculationScope{StartDate: "2026-12-01", EndDate: "2026-12-01", Timezone: "UTC", UserID: 11, GroupID: 31, Multiplier: "0.600000"},
		StartTime: start, EndTime: start.AddDate(0, 0, 1), CreatedBy: 11,
	}
}

func recalculationTestItems() []profitRecalculationItem {
	return []profitRecalculationItem{
		{ID: 1, UserID: 11, GroupID: sql.NullInt64{Int64: 31, Valid: true}, CreatedAt: recalculationTestInput().StartTime.Add(time.Hour), Revenue: "400", OldCost: "140", OldCostKnown: true},
		{ID: 2, UserID: 11, GroupID: sql.NullInt64{Int64: 31, Valid: true}, CreatedAt: recalculationTestInput().StartTime.Add(2 * time.Hour), Revenue: "600", OldCost: "210", OldCostKnown: true},
	}
}

func TestProfitRecalculationSummaryAndFingerprint(t *testing.T) {
	input := recalculationTestInput()
	items := recalculationTestItems()
	got, hash, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, int64(2), got.MatchedRecords)
	require.Equal(t, 1000.0, got.Revenue)
	require.Equal(t, 350.0, got.OldCost)
	require.Equal(t, 650.0, got.OldProfit)
	require.Equal(t, 600.0, got.NewCost)
	require.Equal(t, 400.0, got.NewProfit)
	require.Equal(t, 250.0, got.CostDelta)
	require.Equal(t, -250.0, got.ProfitDelta)
	require.Len(t, hash, 64)
	items[0].Revenue = "401"
	_, changed, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.NotEqual(t, hash, changed)
}

func TestProfitRecalculationRowMultipliersAreIndependent(t *testing.T) {
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: "0.5"}, {UsageLogID: 2, Multiplier: "0.8"}}
	items := recalculationTestItems()
	got, _, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, 680.0, got.NewCost)
	require.Equal(t, 320.0, got.NewProfit)
	require.Equal(t, "200.000000", items[0].NewCost)
	require.Equal(t, "480.000000", items[1].NewCost)
	input.Scope.Items = input.Scope.Items[:1]
	_, _, err = summarizeProfitRecalculation(input, items)
	require.Equal(t, 409, infraerrors.Code(err))
}

func TestProfitRecalculationSelectedIDsRejectInvalidSelections(t *testing.T) {
	for _, selected := range [][]usagestats.ProfitRecalculationRate{
		{}, {{UsageLogID: 0, Multiplier: "0.5"}}, {{UsageLogID: 9007199254740992, Multiplier: "0.5"}},
		{{UsageLogID: 1, Multiplier: "0.5"}, {UsageLogID: 1, Multiplier: "0.8"}},
	} {
		_, err := selectedProfitRecalculationIDs(usagestats.ProfitRecalculationScope{Items: selected})
		require.Equal(t, 400, infraerrors.Code(err))
	}
	_, err := selectedProfitRecalculationIDs(usagestats.ProfitRecalculationScope{Multiplier: "0.5", Items: []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: "0.6"}}})
	require.Equal(t, 400, infraerrors.Code(err))
}

func TestProfitRecalculationEachRateRejectsInvalidMultiplier(t *testing.T) {
	for _, rate := range []string{"", ".5", "1.", "1e2", "-1", "NaN", "0.0000001", "1000001"} {
		input := recalculationTestInput()
		input.Scope.Multiplier = ""
		input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: rate}}
		_, _, err := summarizeProfitRecalculation(input, recalculationTestItems()[:1])
		require.Equal(t, 400, infraerrors.Code(err), rate)
	}
}

func TestProfitRecalculationSelectedRowsMustStillMatchScope(t *testing.T) {
	db, mock := newSQLMock(t)
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: "0.5"}, {UsageLogID: 2, Multiplier: "0.8"}}
	mock.ExpectQuery(`(?s)ul.user_id = \$3 AND ul.group_id = \$4 AND ul.id = ANY\(\$5::bigint\[\]\)`).
		WithArgs(input.StartTime, input.EndTime, int64(11), int64(31), "{1,2}").
		WillReturnRows(sqlmock.NewRows([]string{"id", "user", "group", "created", "revenue", "cost", "known", "override", "batch"}).
			AddRow(1, 11, 31, input.StartTime.Add(time.Hour), "400", "140", true, nil, nil))
	_, err := (&usageLogRepository{sql: db}).PreviewProfitRecalculation(context.Background(), input)
	require.Equal(t, 409, infraerrors.Code(err))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestProfitRecalculationSummaryUnknownCostsAndSixDecimals(t *testing.T) {
	input := recalculationTestInput()
	input.Scope.Multiplier = "0.5"
	items := []profitRecalculationItem{{ID: 1, Revenue: "0.000001", OldCost: "0", OldCostKnown: false}}
	got, _, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, 0.000001, got.NewCost)
	require.Equal(t, int64(1), got.UnknownCostRecords)
	require.Equal(t, 0.0, got.OldProfit)
	input.Scope.Multiplier = "2"
	got, _, err = summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, -0.000001, got.NewProfit)
}

func TestProfitRecalculationPreviewOnlyStoresMetadata(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	input := recalculationTestInput()
	mock.ExpectQuery(`(?s)SELECT ul.id.*LEFT JOIN usage_profit_costs.*ul.user_id = \$3 AND ul.group_id = \$4.*LIMIT 50001`).
		WithArgs(input.StartTime, input.EndTime, int64(11), int64(31)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user", "group", "created", "revenue", "cost", "known", "override", "batch"}).
			AddRow(1, 11, 31, input.StartTime.Add(time.Hour), "1000", "350", true, nil, nil))
	mock.ExpectExec(`INSERT INTO profit_recalculations`).WithArgs(sqlmock.AnyArg(), int64(11), sqlmock.AnyArg(), input.StartTime, input.EndTime, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	got, err := repo.PreviewProfitRecalculation(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, 600.0, got.NewCost)
	require.False(t, got.Confirmed)
	require.WithinDuration(t, time.Now().Add(10*time.Minute), got.ExpiresAt, time.Second)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestProfitRecalculationRefusesUnboundedOrUnauthenticatedScope(t *testing.T) {
	for _, input := range []usagestats.ProfitRecalculationInput{
		{}, {Scope: usagestats.ProfitRecalculationScope{}, StartTime: recalculationTestInput().StartTime, EndTime: recalculationTestInput().EndTime, CreatedBy: 11},
	} {
		repo := &usageLogRepository{}
		_, err := repo.PreviewProfitRecalculation(context.Background(), input)
		require.Equal(t, 400, infraerrors.Code(err))
	}
}

func TestProfitRecalculationRejectsInvalidAmounts(t *testing.T) {
	for _, amount := range []string{"-1", "NaN", "1000000001"} {
		items := recalculationTestItems()
		items[0].Revenue = amount
		_, _, err := summarizeProfitRecalculation(recalculationTestInput(), items)
		require.Error(t, err)
	}
}

func TestProfitRecalculationAnalysisScopedRuleThenPersistedCostThenOriginalPricing(t *testing.T) {
	db, mock := newSQLMock(t)
	input := recalculationTestInput()
	repo := &usageLogRepository{sql: db}
	imagePrice := 0.06
	// A scoped analysis rule is authoritative when its account base is known.
	// Without one, historical per-request costs must still beat both the manual
	// image calculation and original request-time pricing. Match the complete
	// ordered CASE, rather than merely checking that each branch exists.
	costPriority := `CASE
	 WHEN pcr.multiplier IS NOT NULL AND NOT (COALESCE(NULLIF(ul.billing_mode,''),CASE WHEN ul.image_count>0 THEN 'image' ELSE 'token' END)='image' AND ul.account_stats_cost IS NULL) THEN COALESCE(ul.account_stats_cost,ul.total_cost)*pcr.multiplier
	 WHEN pc.cost IS NOT NULL THEN pc.cost
	 WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
	  AND COALESCE(ul.group_id, 0) = $6 AND $7::numeric > 0 THEN
	  GREATEST(COALESCE(ul.image_count, 0), 0) * $7::numeric * COALESCE(ul.account_rate_multiplier, 1)
	 WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image' AND ul.account_stats_cost IS NULL THEN 0
	 ELSE COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)
	 END AS estimated_cost`
	// Latest matching rule only; NULL groups, half-open dates and the frozen
	// historical membership boundary must all remain part of the join.
	latestScopedRule := `LEFT JOIN LATERAL (
	 SELECT rule.id,rule.multiplier FROM profit_analysis_corrections rule
	 WHERE rule.user_id=ul.user_id
	  AND rule.group_id IS NOT DISTINCT FROM ul.group_id
	  AND ul.created_at>=rule.start_time AND ul.created_at<rule.end_time
	  AND ul.id<=rule.snapshot_max_id
	 ORDER BY rule.id DESC LIMIT 1
	) pcr ON TRUE`
	pattern := `(?s)` + regexp.QuoteMeta(costPriority) +
		`.*AND ul.account_stats_cost IS NULL\s+AND pc.cost IS NULL.*` +
		regexp.QuoteMeta(`AND (pcr.multiplier IS NULL OR ul.account_stats_cost IS NULL)`) +
		`.*` + regexp.QuoteMeta(`LEFT JOIN usage_profit_costs pc ON pc.usage_log_id = ul.id`) +
		`\s+` + regexp.QuoteMeta(latestScopedRule)
	mock.ExpectQuery(pattern).
		WithArgs(input.StartTime, input.EndTime, "UTC", int64(11), int64(31), int64(31), imagePrice).
		WillReturnRows(sqlmock.NewRows([]string{
			"dimension", "dimension_key", "dimension_label", "requests", "revenue", "estimated_cost", "profit", "margin",
			"cost_coverage", "image_count", "unpriced_image_requests", "unpriced_image_revenue", "image_cost_override_requests",
		}).AddRow("summary", "", "", int64(1), 1000.0, 600.0, 400.0, 0.4, 1.0, int64(1), int64(0), 0.0, int64(0)))
	got, err := repo.GetProfitAnalysis(context.Background(), usagestats.ProfitAnalysisFilters{
		StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31,
		ImageGroupID: 31, ImageCostPerImage: &imagePrice,
	})
	require.NoError(t, err)
	require.Equal(t, 1000.0, got.Summary.Revenue)
	require.Equal(t, 600.0, got.Summary.EstimatedCost)
	require.Equal(t, 400.0, got.Summary.Profit)
	require.Equal(t, 1.0, got.Summary.CostCoverage)
	require.False(t, got.Summary.ImageCostOverrideApplied)
	require.NotNil(t, got.CostRule)
	require.False(t, got.CostRule.Applied)
	require.NoError(t, mock.ExpectationsWereMet())
}
