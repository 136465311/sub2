package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestUsageLogRepositoryGetProfitAnalysisManualImageCostOverridesStoredCost(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	imageCost := 0.06
	filters := usagestats.ProfitAnalysisFilters{
		StartTime: start, EndTime: end, Timezone: "Asia/Shanghai", GroupID: 7, Model: "banana-image",
		ImageGroupID: 7, ImageCostPerImage: &imageCost,
	}

	// The query evaluates the manual image rule before the stored account cost expression.
	mock.ExpectQuery("(?s)WITH scoped AS \\(.*TO_CHAR\\(ul\\.created_at AT TIME ZONE \\$3, 'YYYY-MM-DD'\\).*WHEN COALESCE\\(NULLIF\\(ul\\.billing_mode, ''\\), CASE WHEN ul\\.image_count > 0 THEN 'image' ELSE 'token' END\\) = 'image'\\s+AND COALESCE\\(ul\\.group_id, 0\\) = \\$6 AND \\$7::numeric > 0 THEN GREATEST.*ELSE COALESCE\\(ul\\.account_stats_cost, ul\\.total_cost\\).*WHERE ul\\.actual_cost > 0 AND ul\\.created_at >= \\$1.*GROUPING SETS").
		WithArgs(start, end, "Asia/Shanghai", int64(7), "banana-image", int64(7), imageCost).
		WillReturnRows(sqlmock.NewRows([]string{
			"dimension", "dimension_key", "dimension_label", "requests", "revenue", "estimated_cost", "profit", "margin",
			"cost_coverage", "image_count", "unpriced_image_requests", "unpriced_image_revenue", "image_cost_override_requests",
		}).
			AddRow("summary", "", "", int64(1), 0.07, 0.06, 0.01, 0.142857142857, 1.0, int64(1), int64(0), 0.0, int64(1)).
			AddRow("daily", "2026-12-01", "2026-12-01", int64(1), 0.07, 0.06, 0.01, 0.142857142857, 1.0, int64(1), int64(0), 0.0, int64(1)).
			AddRow("groups", "7", "Banana", int64(1), 0.07, 0.06, 0.01, 0.142857142857, 1.0, int64(1), int64(0), 0.0, int64(1)).
			AddRow("models", "banana-image", "banana-image", int64(1), 0.07, 0.06, 0.01, 0.142857142857, 1.0, int64(1), int64(0), 0.0, int64(1)))

	got, err := repo.GetProfitAnalysis(context.Background(), filters)
	require.NoError(t, err)
	require.Equal(t, int64(1), got.Summary.Requests)
	require.InDelta(t, 0.07, got.Summary.Revenue, 1e-9)
	require.InDelta(t, 0.06, got.Summary.EstimatedCost, 1e-9)
	require.InDelta(t, 0.01, got.Summary.Profit, 1e-9)
	require.InDelta(t, 1.0/7.0, got.Summary.Margin, 1e-6)
	require.True(t, got.Summary.ImageCostOverrideApplied)
	require.NotNil(t, got.CostRule)
	require.Equal(t, "manual_image_unit_cost", got.CostRule.Type)
	require.True(t, got.CostRule.Applied)
	require.Len(t, got.Daily, 1)
	require.Len(t, got.Groups, 1)
	require.Len(t, got.Models, 1)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetProfitAnalysisKeepsUnpricedImagesOutOfEstimatedCost(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)

	mock.ExpectQuery("(?s)WITH scoped AS \\(.*TO_CHAR\\(ul\\.created_at AT TIME ZONE \\$3, 'YYYY-MM-DD'\\).*WHERE ul\\.actual_cost > 0 AND ul\\.created_at >= \\$1.*GROUPING SETS").
		WithArgs(start, end, "Asia/Shanghai", int64(0), 0.0).
		WillReturnRows(sqlmock.NewRows([]string{
			"dimension", "dimension_key", "dimension_label", "requests", "revenue", "estimated_cost", "profit", "margin",
			"cost_coverage", "image_count", "unpriced_image_requests", "unpriced_image_revenue", "image_cost_override_requests",
		}).
			AddRow("summary", "", "", int64(2), 0.14, 0.06, 0.01, 0.142857142857, 0.5, int64(1), int64(1), 0.07, int64(0)))
	mock.ExpectQuery("(?s)SELECT id, TO_CHAR.*FROM profit_adjustments").
		WithArgs("2026-12-01", "2026-12-02").
		WillReturnRows(sqlmock.NewRows([]string{"id", "date", "amount", "note", "created_at"}))

	got, err := repo.GetProfitAnalysis(context.Background(), usagestats.ProfitAnalysisFilters{StartTime: start, EndTime: end, Timezone: "Asia/Shanghai"})
	require.NoError(t, err)
	require.InDelta(t, 0.14, got.Summary.Revenue, 1e-9)
	require.InDelta(t, 0.06, got.Summary.EstimatedCost, 1e-9)
	require.InDelta(t, 0.01, got.Summary.Profit, 1e-9)
	require.InDelta(t, 0.5, got.Summary.CostCoverage, 1e-9)
	require.Equal(t, int64(1), got.Summary.UnpricedImageRequests)
	require.InDelta(t, 0.07, got.Summary.UnpricedImageRevenue, 1e-9)
	require.Nil(t, got.CostRule)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetProfitAnalysisCountsUngroupedImagesAsUnpriced(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	imageCost := 0.06

	mock.ExpectQuery("(?s)WITH scoped AS \\(.*TO_CHAR\\(ul\\.created_at AT TIME ZONE \\$3, 'YYYY-MM-DD'\\).*AND NOT \\(COALESCE\\(ul.group_id, 0\\) = \\$4 AND \\$5::numeric > 0\\).*WHERE ul\\.actual_cost > 0 AND ul\\.created_at >= \\$1").
		WithArgs(start, end, "Asia/Shanghai", int64(7), imageCost).
		WillReturnRows(sqlmock.NewRows([]string{
			"dimension", "dimension_key", "dimension_label", "requests", "revenue", "estimated_cost", "profit", "margin",
			"cost_coverage", "image_count", "unpriced_image_requests", "unpriced_image_revenue", "image_cost_override_requests",
		}).AddRow("summary", "", "", int64(1), 0.07, 0.0, 0.0, 0.0, 0.0, int64(1), int64(1), 0.07, int64(0)))
	mock.ExpectQuery("(?s)SELECT id, TO_CHAR.*FROM profit_adjustments").
		WithArgs("2026-12-01", "2026-12-02").
		WillReturnRows(sqlmock.NewRows([]string{"id", "date", "amount", "note", "created_at"}))

	got, err := repo.GetProfitAnalysis(context.Background(), usagestats.ProfitAnalysisFilters{
		StartTime: start, EndTime: end, Timezone: "Asia/Shanghai", ImageGroupID: 7, ImageCostPerImage: &imageCost,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), got.Summary.UnpricedImageRequests)
	require.InDelta(t, 0.07, got.Summary.UnpricedImageRevenue, 1e-9)
	require.False(t, got.Summary.ImageCostOverrideApplied)
	require.NotNil(t, got.CostRule)
	require.False(t, got.CostRule.Applied)
	require.NoError(t, mock.ExpectationsWereMet())
}
