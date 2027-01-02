//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Execute the real query: sqlmock cannot detect PostgreSQL inferring an integer
// parameter from "$n > 0" and then rejecting a fractional image unit cost.
func TestUsageLogRepositoryGetProfitAnalysisPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := newProfitAnalysisIntegrationDB(t, ctx)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	imageCost := 0.06

	t.Run("fractional_image_cost", func(t *testing.T) {
		got, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{
			StartTime: start, EndTime: end, Timezone: "Asia/Shanghai",
			ImageGroupID: 31, ImageCostPerImage: &imageCost,
		})
		require.NoError(t, err)
		require.Equal(t, int64(3), got.Summary.Requests)
		require.InDelta(t, 1.4, got.Summary.Revenue, 1e-9)
		// Two images at 0.06 with a 1.5 account multiplier, plus token cost 0.3.
		require.InDelta(t, 0.48, got.Summary.EstimatedCost, 1e-9)
		require.InDelta(t, 0.52, got.Summary.Profit, 1e-9)
		require.True(t, got.Summary.ImageCostOverrideApplied)
		require.Equal(t, int64(1), got.Summary.UnpricedImageRequests)
		require.InDelta(t, 0.4, got.Summary.UnpricedImageRevenue, 1e-9)
		require.NotNil(t, got.CostRule)
		require.True(t, got.CostRule.Applied)
	})

	t.Run("fractional_image_cost_with_all_optional_filters", func(t *testing.T) {
		billingType := int8(1)
		got, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{
			StartTime: start, EndTime: end, Timezone: "Asia/Shanghai",
			UserID: 11, AccountID: 21, GroupID: 31, Model: "banana-image", BillingType: &billingType,
			ImageGroupID: 31, ImageCostPerImage: &imageCost,
		})
		require.NoError(t, err)
		require.Equal(t, int64(1), got.Summary.Requests)
		require.InDelta(t, 0.3, got.Summary.Revenue, 1e-9)
		require.InDelta(t, 0.18, got.Summary.EstimatedCost, 1e-9)
		require.InDelta(t, 0.12, got.Summary.Profit, 1e-9)
		require.InDelta(t, 0.4, got.Summary.Margin, 1e-9)
		require.InDelta(t, 1.0, got.Summary.CostCoverage, 1e-9)
		require.True(t, got.Summary.ImageCostOverrideApplied)
		require.NotNil(t, got.CostRule)
		require.Equal(t, int64(31), got.CostRule.GroupID)
		require.InDelta(t, imageCost, got.CostRule.CostPerImage, 1e-9)
		require.True(t, got.CostRule.Applied)
		require.Len(t, got.Daily, 1)
		require.Equal(t, "2026-12-01", got.Daily[0].Date)
		require.Len(t, got.Accounts, 1)
		require.Equal(t, int64(21), got.Accounts[0].AccountID)
		require.Equal(t, int64(2), got.Accounts[0].ImageCount)
		require.Len(t, got.Users, 1)
		require.Equal(t, int64(11), got.Users[0].UserID)
		require.Len(t, got.Groups, 1)
		require.Equal(t, int64(31), got.Groups[0].GroupID)
		require.Len(t, got.Models, 1)
		require.Equal(t, "banana-image", got.Models[0].Model)
	})

	t.Run("stored_cost_without_override", func(t *testing.T) {
		got, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{
			StartTime: start, EndTime: end, Timezone: "Asia/Shanghai",
		})
		require.NoError(t, err)
		require.Equal(t, int64(3), got.Summary.Requests)
		require.InDelta(t, 1.4, got.Summary.Revenue, 1e-9)
		// Stored image cost 0.04 * 1.5, token cost 0.2 * 1.5; the other image is unpriced.
		require.InDelta(t, 0.36, got.Summary.EstimatedCost, 1e-9)
		require.InDelta(t, 0.64, got.Summary.Profit, 1e-9)
		require.InDelta(t, 1.0/1.4, got.Summary.CostCoverage, 1e-9)
		require.Equal(t, int64(1), got.Summary.UnpricedImageRequests)
		require.InDelta(t, 0.4, got.Summary.UnpricedImageRevenue, 1e-9)
		require.False(t, got.Summary.ImageCostOverrideApplied)
		require.Nil(t, got.CostRule)
	})

	t.Run("empty_window", func(t *testing.T) {
		got, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{
			StartTime: end, EndTime: end.AddDate(0, 0, 1), Timezone: "Asia/Shanghai",
		})
		require.NoError(t, err)
		require.Equal(t, usagestats.ProfitAnalysisSummary{}, got.Summary)
		require.Empty(t, got.Daily)
		require.Empty(t, got.Accounts)
		require.Empty(t, got.Users)
		require.Empty(t, got.Groups)
		require.Empty(t, got.Models)
		require.Nil(t, got.CostRule)
	})
}

func TestUsageLogRepositoryGetProfitAnalysisPostgresLegacyImageModes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		billingMode any
		isImage     bool
	}{
		{name: "null_legacy_image", billingMode: nil, isImage: true},
		{name: "empty_legacy_image", billingMode: "", isImage: true},
		{name: "explicit_token_with_image_counter", billingMode: "token"},
		{name: "explicit_video_with_image_counter", billingMode: "video"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			db := newProfitAnalysisIntegrationDB(t, ctx)
			_, err := db.ExecContext(ctx, "TRUNCATE usage_logs")
			require.NoError(t, err)
			start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			_, err = db.ExecContext(ctx, `
				INSERT INTO usage_logs (
					id, user_id, account_id, group_id, model, billing_type, billing_mode,
					image_count, actual_cost, total_cost, account_stats_cost,
					account_rate_multiplier, created_at
				) VALUES (1, 11, 21, 31, 'legacy-media', 0, $1, 2, 0.3, 0.5, NULL, 1.5, $2)
			`, tc.billingMode, start.Add(time.Hour))
			require.NoError(t, err)
			repo := &usageLogRepository{sql: db}
			filters := usagestats.ProfitAnalysisFilters{
				StartTime: start, EndTime: start.AddDate(0, 0, 1), Timezone: "Asia/Shanghai",
			}

			t.Run("without_override", func(t *testing.T) {
				got, err := repo.GetProfitAnalysis(ctx, filters)
				require.NoError(t, err)
				require.Equal(t, int64(1), got.Summary.Requests)
				require.InDelta(t, 0.3, got.Summary.Revenue, 1e-9)
				require.Nil(t, got.CostRule)
				require.False(t, got.Summary.ImageCostOverrideApplied)
				require.Len(t, got.Accounts, 1)
				if tc.isImage {
					// Historical images without an account cost must remain unpriced.
					require.Zero(t, got.Summary.EstimatedCost)
					require.Zero(t, got.Summary.Profit)
					require.Zero(t, got.Summary.Margin)
					require.Zero(t, got.Summary.CostCoverage)
					require.Equal(t, int64(1), got.Summary.UnpricedImageRequests)
					require.InDelta(t, 0.3, got.Summary.UnpricedImageRevenue, 1e-9)
					require.Equal(t, int64(2), got.Accounts[0].ImageCount)
				} else {
					// Explicit billing modes take precedence over the legacy image counter.
					require.InDelta(t, 0.75, got.Summary.EstimatedCost, 1e-9)
					require.InDelta(t, -0.45, got.Summary.Profit, 1e-9)
					require.InDelta(t, -1.5, got.Summary.Margin, 1e-9)
					require.InDelta(t, 1.0, got.Summary.CostCoverage, 1e-9)
					require.Zero(t, got.Summary.UnpricedImageRequests)
					require.Zero(t, got.Accounts[0].ImageCount)
				}
			})

			t.Run("with_fractional_override", func(t *testing.T) {
				imageCost := 0.06
				manualFilters := filters
				manualFilters.ImageGroupID = 31
				manualFilters.ImageCostPerImage = &imageCost
				got, err := repo.GetProfitAnalysis(ctx, manualFilters)
				require.NoError(t, err)
				require.Equal(t, int64(1), got.Summary.Requests)
				require.InDelta(t, 0.3, got.Summary.Revenue, 1e-9)
				require.InDelta(t, 1.0, got.Summary.CostCoverage, 1e-9)
				require.Zero(t, got.Summary.UnpricedImageRequests)
				require.NotNil(t, got.CostRule)
				require.Equal(t, tc.isImage, got.CostRule.Applied)
				require.Equal(t, tc.isImage, got.Summary.ImageCostOverrideApplied)
				require.Len(t, got.Accounts, 1)
				if tc.isImage {
					require.InDelta(t, 0.18, got.Summary.EstimatedCost, 1e-9)
					require.InDelta(t, 0.12, got.Summary.Profit, 1e-9)
					require.InDelta(t, 0.4, got.Summary.Margin, 1e-9)
					require.Equal(t, int64(2), got.Accounts[0].ImageCount)
				} else {
					require.InDelta(t, 0.75, got.Summary.EstimatedCost, 1e-9)
					require.InDelta(t, -0.45, got.Summary.Profit, 1e-9)
					require.InDelta(t, -1.5, got.Summary.Margin, 1e-9)
					require.Zero(t, got.Accounts[0].ImageCount)
				}
			})
		})
	}
}

func TestUsageLogRepositoryGetProfitAnalysisPostgresDateWindow(t *testing.T) {
	for _, tc := range []struct {
		name     string
		timezone string
		date     string
		hours    time.Duration
	}{
		{name: "shanghai_midnight", timezone: "Asia/Shanghai", date: "2026-12-01", hours: 24},
		{name: "new_york_dst_start", timezone: "America/New_York", date: "2026-03-08", hours: 23},
		{name: "new_york_dst_end", timezone: "America/New_York", date: "2026-11-01", hours: 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			db := newProfitAnalysisIntegrationDB(t, ctx)
			_, err := db.ExecContext(ctx, "TRUNCATE usage_logs")
			require.NoError(t, err)
			location, err := time.LoadLocation(tc.timezone)
			require.NoError(t, err)
			start, err := time.ParseInLocation("2006-01-02", tc.date, location)
			require.NoError(t, err)
			end := start.AddDate(0, 0, 1)
			require.Equal(t, tc.hours*time.Hour, end.Sub(start))
			for index, at := range []time.Time{
				start.Add(-time.Microsecond), start, end.Add(-time.Microsecond), end,
			} {
				_, err = db.ExecContext(ctx, `
					INSERT INTO usage_logs (
						id, user_id, account_id, group_id, model, billing_type, billing_mode,
						image_count, actual_cost, total_cost, account_stats_cost,
						account_rate_multiplier, created_at
					) VALUES ($1, 11, 21, 31, 'boundary-token', 0, 'token', 0, 1, 0.2, NULL, NULL, $2)
				`, index+1, at)
				require.NoError(t, err)
			}
			repo := &usageLogRepository{sql: db}
			got, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{
				StartTime: start, EndTime: end, Timezone: tc.timezone,
			})
			require.NoError(t, err)
			// Only the exact start and the last microsecond are included in [start, end).
			require.Equal(t, int64(2), got.Summary.Requests)
			require.InDelta(t, 2.0, got.Summary.Revenue, 1e-9)
			require.InDelta(t, 0.4, got.Summary.EstimatedCost, 1e-9)
			require.InDelta(t, 1.6, got.Summary.Profit, 1e-9)
			require.Len(t, got.Daily, 1)
			require.Equal(t, tc.date, got.Daily[0].Date)
			require.InDelta(t, 2.0, got.Daily[0].Revenue, 1e-9)
		})
	}
}

func TestUsageLogRepositoryProfitAdjustmentsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := newProfitAnalysisIntegrationDB(t, ctx)
	repo := &usageLogRepository{sql: db}
	for _, input := range []usagestats.CreateProfitAdjustmentInput{
		{Date: "2026-11-30", Amount: "100", CreatedBy: 11},
		{Date: "2026-12-01", Amount: "10.250001", Note: "increase", CreatedBy: 11},
		{Date: "2026-12-01", Amount: "-2.000001", Note: "decrease", CreatedBy: 11},
		{Date: "2026-12-02", Amount: "-3.25", Note: "adjustment only day", CreatedBy: 11},
		{Date: "2026-12-03", Amount: "100", CreatedBy: 11},
	} {
		_, err := repo.CreateProfitAdjustment(ctx, input)
		require.NoError(t, err)
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, location)
	filters := usagestats.ProfitAnalysisFilters{StartTime: start, EndTime: start.AddDate(0, 0, 2), Timezone: "Asia/Shanghai"}
	// Recreate the repository to prove entries are read from persistent storage.
	reloaded := &usageLogRepository{sql: db}
	got, err := reloaded.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Len(t, got.Adjustments, 3)
	require.Equal(t, 5.0, got.Summary.ManualAdjustment)
	require.InDelta(t, 5.64, got.Summary.Profit, 1e-9)
	require.InDelta(t, 5.64, got.Summary.Margin, 1e-9)
	require.InDelta(t, 1.4, got.Summary.Revenue, 1e-9)
	require.InDelta(t, .36, got.Summary.EstimatedCost, 1e-9)
	require.Len(t, got.Daily, 2)
	require.InDelta(t, 8.89, got.Daily[0].Profit, 1e-9)
	require.Equal(t, 8.25, got.Daily[0].ManualAdjustment)
	require.Equal(t, -3.25, got.Daily[1].Profit)
	require.Zero(t, got.Daily[1].Revenue)
	filters.UserID = 11
	filtered, err := reloaded.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Empty(t, filtered.Adjustments)
	require.Zero(t, filtered.Summary.ManualAdjustment)
	require.InDelta(t, .64, filtered.Summary.Profit, 1e-9)
}

func newProfitAnalysisIntegrationDB(t *testing.T, ctx context.Context) *sql.DB {
	t.Helper()
	schema := pq.QuoteIdentifier(fmt.Sprintf("profit_analysis_%d", time.Now().UnixNano()))
	_, err := integrationDB.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	})

	dsn, err := url.Parse(integrationDSN)
	require.NoError(t, err)
	query := dsn.Query()
	query.Set("search_path", schema)
	dsn.RawQuery = query.Encode()
	db, err := sql.Open("postgres", dsn.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(ctx, `
		CREATE TABLE users (id BIGINT PRIMARY KEY, email TEXT NOT NULL);
		CREATE TABLE accounts (id BIGINT PRIMARY KEY, name TEXT NOT NULL);
		CREATE TABLE groups (id BIGINT PRIMARY KEY, name TEXT NOT NULL);
		CREATE TABLE profit_adjustments (
			id BIGSERIAL PRIMARY KEY,
			adjustment_date DATE NOT NULL,
			amount NUMERIC(16,6) NOT NULL,
			note VARCHAR(500) NOT NULL DEFAULT '',
			created_by BIGINT REFERENCES users(id),
			created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE usage_logs (
			id BIGINT PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id),
			account_id BIGINT NOT NULL REFERENCES accounts(id),
			group_id BIGINT REFERENCES groups(id),
			model TEXT NOT NULL,
			requested_model TEXT,
			billing_type SMALLINT NOT NULL,
			billing_mode TEXT,
			image_count INTEGER,
			actual_cost NUMERIC(20,10) NOT NULL,
			total_cost NUMERIC(20,10) NOT NULL,
			account_stats_cost NUMERIC(20,10),
			account_rate_multiplier NUMERIC(10,4),
			created_at TIMESTAMPTZ NOT NULL
		);
		CREATE TABLE usage_profit_costs (usage_log_id BIGINT PRIMARY KEY, cost NUMERIC(20,6), batch_id UUID);
		INSERT INTO users VALUES (11, 'profit@example.test'), (12, 'other@example.test');
		INSERT INTO accounts VALUES (21, 'Banana account'), (22, 'Other account');
		INSERT INTO groups VALUES (31, 'Banana'), (32, 'Other group');
		INSERT INTO usage_logs (
			id, user_id, account_id, group_id, model, requested_model, billing_type,
			billing_mode, image_count, actual_cost, total_cost, account_stats_cost,
			account_rate_multiplier, created_at
		) VALUES
			(1, 11, 21, 31, 'upstream-image', 'banana-image', 1,
			 'image', 2, 0.3, 0.5, 0.04, 1.5, TIMESTAMPTZ '2026-12-01 01:00:00+00'),
			(2, 11, 21, 31, 'token-model', NULL, 0,
			 'token', 0, 0.7, 0.4, 0.2, 1.5, TIMESTAMPTZ '2026-12-01 02:00:00+00'),
			(3, 12, 22, 32, 'other-image', NULL, 0,
			 'image', 1, 0.4, 0.2, NULL, NULL, TIMESTAMPTZ '2026-12-01 03:00:00+00');
	`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("258_profit_analysis_corrections.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	migration, err = migrations.FS.ReadFile("259_profit_effective_time_rules.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	return db
}
