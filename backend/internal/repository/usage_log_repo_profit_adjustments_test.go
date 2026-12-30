package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestUsageLogRepositoryCreateProfitAdjustment(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	now := time.Now().UTC()
	mock.ExpectQuery("(?s)INSERT INTO profit_adjustments.*VALUES.*RETURNING").
		WithArgs("2026-12-01", "-5.250000", "correction", int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "date", "amount", "note", "created_at"}).AddRow(1, "2026-12-01", "-5.250000", "correction", now))
	got, err := repo.CreateProfitAdjustment(context.Background(), usagestats.CreateProfitAdjustmentInput{Date: "2026-12-01", Amount: "-5.250000", Note: "correction", CreatedBy: 7})
	require.NoError(t, err)
	require.Equal(t, int64(1), got.ID)
	require.Equal(t, -5.25, got.Amount)
	require.Equal(t, now, got.CreatedAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetProfitAnalysisIncludesAdjustmentsWithImageCostRule(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("(?s)WITH scoped AS").WillReturnRows(sqlmock.NewRows([]string{
		"dimension", "dimension_key", "dimension_label", "requests", "revenue", "estimated_cost", "profit", "margin",
		"cost_coverage", "image_count", "unpriced_image_requests", "unpriced_image_revenue", "image_cost_override_requests",
	}).AddRow("summary", "", "", 0, 0, 0, 0, 0, 0, 0, 0, 0, 0))
	mock.ExpectQuery("(?s)SELECT id, TO_CHAR.*FROM profit_adjustments").
		WithArgs("2026-12-01", "2026-12-01").
		WillReturnRows(sqlmock.NewRows([]string{"id", "date", "amount", "note", "created_at"}).AddRow(1, "2026-12-01", "-1.25", "manual", start))
	cost := .06
	got, err := repo.GetProfitAnalysis(context.Background(), usagestats.ProfitAnalysisFilters{
		StartTime: start, EndTime: start.AddDate(0, 0, 1), Timezone: "UTC", ImageGroupID: 7, ImageCostPerImage: &cost,
	})
	require.NoError(t, err)
	require.Equal(t, -1.25, got.Summary.Profit)
	require.Equal(t, -1.25, got.Summary.ManualAdjustment)
	require.Len(t, got.Adjustments, 1)
	require.Len(t, got.Daily, 1)
	require.Equal(t, -1.25, got.Daily[0].Profit)
	require.NotNil(t, got.CostRule)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryProfitAdjustmentsDateWindowAndMerge(t *testing.T) {
	for _, tc := range []struct{ name, tz, start, end, first, last string }{
		{"shanghai", "Asia/Shanghai", "2026-12-01T00:00:00+08:00", "2026-12-03T00:00:00+08:00", "2026-12-01", "2026-12-02"},
		{"dst_start", "America/New_York", "2026-03-08T00:00:00-05:00", "2026-03-09T00:00:00-04:00", "2026-03-08", "2026-03-08"},
		{"partial_today", "Asia/Shanghai", "2026-12-01T00:00:00+08:00", "2026-12-02T13:00:00+08:00", "2026-12-01", "2026-12-02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			repo := &usageLogRepository{sql: db}
			start, err := time.Parse(time.RFC3339, tc.start)
			require.NoError(t, err)
			end, err := time.Parse(time.RFC3339, tc.end)
			require.NoError(t, err)
			now := time.Now()
			mock.ExpectQuery("(?s)SELECT id, TO_CHAR.*FROM profit_adjustments.*adjustment_date >= \\$1::date AND adjustment_date <= \\$2::date").
				WithArgs(tc.first, tc.last).
				WillReturnRows(sqlmock.NewRows([]string{"id", "date", "amount", "note", "created_at"}).
					AddRow(3, tc.last, "3.000000", "extra", now).
					AddRow(2, tc.first, "-2.000000", "subtract", now).
					AddRow(1, tc.first, "10.000000", "add", now))
			report := &usagestats.ProfitAnalysisResponse{
				Summary: usagestats.ProfitAnalysisSummary{Requests: 1, Revenue: 100, EstimatedCost: 40, Profit: 60, Margin: .6, CostCoverage: 1},
				Daily:   []usagestats.ProfitAnalysisDaily{{Date: tc.first, Revenue: 100, EstimatedCost: 40, Profit: 60}},
			}
			err = repo.applyProfitAdjustments(context.Background(), usagestats.ProfitAnalysisFilters{StartTime: start, EndTime: end, Timezone: tc.tz}, report)
			require.NoError(t, err)
			require.Equal(t, 11.0, report.Summary.ManualAdjustment)
			require.Equal(t, 71.0, report.Summary.Profit)
			require.InDelta(t, .71, report.Summary.Margin, 1e-12)
			require.Equal(t, 100.0, report.Summary.Revenue)
			require.Equal(t, 40.0, report.Summary.EstimatedCost)
			require.Equal(t, int64(1), report.Summary.Requests)
			require.Len(t, report.Adjustments, 3)
			if tc.first == tc.last {
				require.Len(t, report.Daily, 1)
				require.Equal(t, 71.0, report.Daily[0].Profit)
			} else {
				require.Len(t, report.Daily, 2)
				require.Equal(t, 68.0, report.Daily[0].Profit)
				require.Equal(t, 8.0, report.Daily[0].ManualAdjustment)
				require.Equal(t, 3.0, report.Daily[1].Profit)
				require.Zero(t, report.Daily[1].Revenue)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestUsageLogRepositoryProfitAdjustmentsExcludedFromEntityFilters(t *testing.T) {
	billing := int8(0)
	for _, filters := range []usagestats.ProfitAnalysisFilters{{UserID: 1}, {AccountID: 1}, {GroupID: 1}, {Model: "m"}, {BillingType: &billing}} {
		db, mock := newSQLMock(t)
		repo := &usageLogRepository{sql: db}
		report := &usagestats.ProfitAnalysisResponse{Summary: usagestats.ProfitAnalysisSummary{Profit: 60}}
		require.NoError(t, repo.applyProfitAdjustments(context.Background(), filters, report))
		require.NotNil(t, report.Adjustments)
		require.Empty(t, report.Adjustments)
		require.Equal(t, 60.0, report.Summary.Profit)
		require.NoError(t, mock.ExpectationsWereMet())
	}
}

func TestUsageLogRepositoryProfitAdjustmentsFailure(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	failure := errors.New("database failed")
	mock.ExpectQuery("(?s)SELECT id, TO_CHAR.*FROM profit_adjustments").WillReturnError(failure)
	err := repo.applyProfitAdjustments(context.Background(), usagestats.ProfitAnalysisFilters{Timezone: "UTC"}, &usagestats.ProfitAnalysisResponse{})
	require.ErrorIs(t, err, failure)
	mock.ExpectQuery("(?s)INSERT INTO profit_adjustments").WillReturnError(failure)
	_, err = repo.CreateProfitAdjustment(context.Background(), usagestats.CreateProfitAdjustmentInput{})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestMergeProfitAdjustmentsWithoutUsageAndExactDecimalCancellation(t *testing.T) {
	report := &usagestats.ProfitAnalysisResponse{Adjustments: []usagestats.ProfitAdjustment{
		{Date: "2026-12-01", Amount: .1}, {Date: "2026-12-01", Amount: .2}, {Date: "2026-12-01", Amount: -.3},
		{Date: "2026-12-02", Amount: -5},
	}}
	mergeProfitAdjustments(report)
	require.Equal(t, -5.0, report.Summary.Profit)
	require.Zero(t, report.Summary.Margin)
	require.Len(t, report.Daily, 2)
	require.Zero(t, report.Daily[0].Profit)
	require.Equal(t, -5.0, report.Daily[1].Profit)
}
