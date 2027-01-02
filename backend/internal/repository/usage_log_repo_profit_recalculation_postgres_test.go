package repository

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// This opt-in test only accepts the isolated fixture instance, never an app DSN.
func newProfitRecalculationPostgresFixture(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("PROFIT_RECALCULATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set PROFIT_RECALCULATION_TEST_DSN to the isolated localhost:55439 fixture")
	}
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	if u.Hostname() != "127.0.0.1" || u.Port() != "55439" {
		t.Fatal("refusing non-fixture PostgreSQL address")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("profit_recalculation_%d", time.Now().UnixNano())
	_, err = admin.Exec(`CREATE SCHEMA ` + pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec(`DROP SCHEMA IF EXISTS ` + pq.QuoteIdentifier(schema) + ` CASCADE`) })
	values := u.Query()
	values.Set("search_path", schema)
	u.RawQuery = values.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE users (id BIGINT PRIMARY KEY, email TEXT NOT NULL, balance NUMERIC NOT NULL DEFAULT 100);
		CREATE TABLE accounts (id BIGINT PRIMARY KEY, name TEXT NOT NULL,rate_multiplier NUMERIC(10,4),extra JSONB NOT NULL DEFAULT '{}');
		CREATE TABLE groups (id BIGINT PRIMARY KEY, name TEXT NOT NULL);
		CREATE TABLE usage_logs (
		 id BIGINT PRIMARY KEY, user_id BIGINT NOT NULL, account_id BIGINT NOT NULL, group_id BIGINT,
		 model TEXT NOT NULL, requested_model TEXT, billing_type SMALLINT NOT NULL DEFAULT 0,
		 billing_mode TEXT DEFAULT 'token', image_count INTEGER DEFAULT 0, actual_cost NUMERIC(20,10) NOT NULL,
		 total_cost NUMERIC(20,10) NOT NULL, account_stats_cost NUMERIC(20,10), account_rate_multiplier NUMERIC(10,4),
		 created_at TIMESTAMPTZ NOT NULL);
		CREATE TABLE profit_adjustments (id BIGSERIAL PRIMARY KEY, adjustment_date DATE, amount NUMERIC, note TEXT DEFAULT '',created_at TIMESTAMPTZ DEFAULT NOW());
		INSERT INTO users(id,email) VALUES (11,'a@example.test'),(12,'b@example.test');
		INSERT INTO accounts(id,name) VALUES (21,'A'),(22,'B');
		INSERT INTO groups VALUES (31,'A'),(32,'B');
		INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES
		 (1,11,21,31,'model-a',400,140,'2026-12-01T01:00:00Z'),
		 (2,11,22,31,'model-b',600,210,'2026-12-01T02:00:00Z'),
		 (3,12,21,31,'model-a',500,100,'2026-12-01T03:00:00Z'),
		 (4,11,21,32,'model-a',300,100,'2026-12-01T04:00:00Z'),
		 (5,11,21,31,'model-a',100,20,'2026-12-02T01:00:00Z');
	`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("256_profit_recalculations.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	migration, err = migrations.FS.ReadFile("257_profit_upstream_multiplier.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	migration, err = migrations.FS.ReadFile("258_profit_analysis_corrections.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	migration, err = migrations.FS.ReadFile("259_profit_effective_time_rules.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	return db
}

func TestProfitRecalculationPostgresPreviewConfirmPersistence(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	filters := usagestats.ProfitAnalysisFilters{StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31}
	before, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 1000.0, before.Summary.Revenue)
	require.Equal(t, 350.0, before.Summary.EstimatedCost)
	require.Equal(t, 650.0, before.Summary.Profit)
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(2), preview.MatchedRecords)
	require.Equal(t, 600.0, preview.NewCost)
	require.Equal(t, 400.0, preview.NewProfit)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Zero(t, count)
	t.Logf("PREVIEW id=%s records=%d old_cost=%.6f new_cost=%.6f ledger_cost_rows=%d", preview.ID, preview.MatchedRecords, preview.OldCost, preview.NewCost, count)
	confirmed, err := repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	require.True(t, confirmed.Confirmed)
	// New repository instance simulates a subsequent request/page refresh.
	reloaded := &usageLogRepository{sql: db, db: db}
	after, err := reloaded.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 1000.0, after.Summary.Revenue)
	require.Equal(t, 600.0, after.Summary.EstimatedCost)
	require.Equal(t, 400.0, after.Summary.Profit)
	require.Len(t, after.Accounts, 2)
	require.Len(t, after.Models, 2)
	require.Equal(t, 1.0, after.Summary.CostCoverage)
	// Persisted real cost wins even over a screen-local image rule.
	_, err = db.Exec(`UPDATE usage_logs SET billing_mode='image',image_count=2,account_stats_cost=NULL WHERE id=1`)
	require.NoError(t, err)
	price := 0.01
	filters.ImageGroupID = 31
	filters.ImageCostPerImage = &price
	withImageRule, err := reloaded.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 600.0, withImageRule.Summary.EstimatedCost)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Equal(t, 2, count)
	var auditCount int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculation_items`).Scan(&auditCount))
	require.Equal(t, 2, auditCount)
	var consumption, balance float64
	require.NoError(t, db.QueryRow(`SELECT SUM(actual_cost) FROM usage_logs WHERE id IN (1,2)`).Scan(&consumption))
	require.Equal(t, 1000.0, consumption)
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=11`).Scan(&balance))
	require.Equal(t, 100.0, balance)
	retry, err := repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	require.Equal(t, confirmed.ConfirmedAt, retry.ConfirmedAt)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculation_items`).Scan(&auditCount))
	require.Equal(t, 2, auditCount)
	var unrelated int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs WHERE usage_log_id IN (3,4,5)`).Scan(&unrelated))
	require.Zero(t, unrelated)
	t.Logf("CONFIRMED persisted_cost=%.6f persisted_profit=%.6f audit_rows=%d balance=%.6f consumption=%.6f unrelated_writes=%d duplicate_audit_rows=0", after.Summary.EstimatedCost, after.Summary.Profit, auditCount, balance, consumption, unrelated)
}

func TestProfitRecalculationPostgresRejectsStaleExpiredAndForeignPreviews(t *testing.T) {
	for _, scenario := range []string{"consumption_changed", "membership_changed", "cost_changed", "expired", "other_actor"} {
		t.Run(scenario, func(t *testing.T) {
			db := newProfitRecalculationPostgresFixture(t)
			repo := &usageLogRepository{sql: db, db: db}
			ctx := context.Background()
			input := recalculationTestInput()
			preview, err := repo.PreviewProfitRecalculation(ctx, input)
			require.NoError(t, err)
			actor := int64(11)
			expected := 409
			switch scenario {
			case "consumption_changed":
				_, err = db.Exec(`UPDATE usage_logs SET actual_cost=401 WHERE id=1`)
			case "membership_changed":
				_, err = db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES (9,11,21,31,'new',1,0.2,'2026-12-01T05:00:00Z')`)
			case "cost_changed":
				_, err = db.Exec(`UPDATE usage_logs SET total_cost=141 WHERE id=1`)
			case "expired":
				_, err = db.Exec(`UPDATE profit_recalculations SET expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1::uuid`, preview.ID)
			case "other_actor":
				actor = 12
				expected = 403
			}
			require.NoError(t, err)
			_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, actor)
			require.Equal(t, expected, infraerrors.Code(err))
			var costs, audits int
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&costs))
			require.Zero(t, costs)
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculation_items`).Scan(&audits))
			require.Zero(t, audits)
			t.Logf("REJECTED scenario=%s status=%d cost_rows=%d audit_rows=%d", scenario, expected, costs, audits)
		})
	}
}

func TestProfitRecalculationPostgresOverlappingBatchesAndAtomicFailure(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	first, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	input.Scope.Multiplier = "0.7"
	second, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, first.ID, 11)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, second.ID, 11)
	require.Equal(t, 409, infraerrors.Code(err))
	third, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE FUNCTION fail_profit_cost_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture rollback'; END; $$;
	 CREATE TRIGGER fixture_fail BEFORE UPDATE ON usage_profit_costs FOR EACH ROW EXECUTE FUNCTION fail_profit_cost_write();`)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, third.ID, 11)
	require.Error(t, err)
	var cost float64
	var auditCount int
	var confirmed bool
	require.NoError(t, db.QueryRow(`SELECT SUM(cost) FROM usage_profit_costs`).Scan(&cost))
	require.Equal(t, 600.0, cost)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculation_items WHERE batch_id=$1::uuid`, third.ID).Scan(&auditCount))
	require.Zero(t, auditCount)
	require.NoError(t, db.QueryRow(`SELECT confirmed_at IS NOT NULL FROM profit_recalculations WHERE id=$1::uuid`, third.ID).Scan(&confirmed))
	require.False(t, confirmed)
	t.Logf("ATOMIC_FAILURE preserved_cost=%.6f failed_batch_audit_rows=%d confirmed=%v", cost, auditCount, confirmed)
}

func TestProfitRecalculationPostgresDetailsAndIndependentRowRates(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	details, err := repo.ListProfitRecalculationDetails(ctx, input, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), details.Total)
	require.Equal(t, 1, details.Page)
	require.Equal(t, 1, details.PageSize)
	require.Len(t, details.Items, 1)
	require.Equal(t, int64(2), details.Items[0].UsageLogID)
	require.Equal(t, "a@example.test", details.Items[0].UserEmail)
	require.Equal(t, int64(31), *details.Items[0].GroupID)
	require.Equal(t, 600.0, details.Items[0].Revenue)
	require.Equal(t, 210.0, details.Items[0].Cost)
	require.Equal(t, 390.0, details.Items[0].Profit)
	require.True(t, details.Items[0].CostKnown)
	second, err := repo.ListProfitRecalculationDetails(ctx, input, 2, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), second.Items[0].UsageLogID)
	empty, err := repo.ListProfitRecalculationDetails(ctx, input, 3, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), empty.Total)
	require.Empty(t, empty.Items)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculations`).Scan(&count))
	require.Zero(t, count, "listing must not create a preview")
	input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: "0.5"}, {UsageLogID: 2, Multiplier: "0.8"}}
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	require.Equal(t, 680.0, preview.NewCost)
	require.Equal(t, 320.0, preview.NewProfit)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Zero(t, count)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	listed, err := (&usageLogRepository{sql: db, db: db}).ListProfitRecalculationDetails(ctx, recalculationTestInput(), 1, 20)
	require.NoError(t, err)
	require.Equal(t, 480.0, listed.Items[0].Cost)
	require.Equal(t, 200.0, listed.Items[1].Cost)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculation_items`).Scan(&count))
	require.Equal(t, 2, count)
	t.Logf("ROW_RATES records=%d row1_cost=200 row2_cost=480 total_cost=%.6f total_profit=%.6f preview_writes=0 audit_rows=%d", preview.MatchedRecords, preview.NewCost, preview.NewProfit, count)
}

func TestProfitRecalculationPostgresOnlySelectedDetailChanges(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: "0.5"}}
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(1), preview.MatchedRecords)
	require.Equal(t, 400.0, preview.Revenue)
	// New unselected paid usage in the same filter must not broaden a row edit.
	_, err = db.Exec(`INSERT INTO usage_logs(id,user_id,account_id,group_id,model,actual_cost,total_cost,created_at) VALUES (9,11,21,31,'new',50,10,'2026-12-01T05:00:00Z')`)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	var selectedCost float64
	var unrelated int
	require.NoError(t, db.QueryRow(`SELECT cost FROM usage_profit_costs WHERE usage_log_id=1`).Scan(&selectedCost))
	require.Equal(t, 200.0, selectedCost)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs WHERE usage_log_id IN (2,3,4,5,9)`).Scan(&unrelated))
	require.Zero(t, unrelated)
	filters := usagestats.ProfitAnalysisFilters{StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "UTC", UserID: 11, GroupID: 31}
	report, err := repo.GetProfitAnalysis(ctx, filters)
	require.NoError(t, err)
	require.Equal(t, 1050.0, report.Summary.Revenue)
	require.Equal(t, 420.0, report.Summary.EstimatedCost)
	require.Equal(t, 630.0, report.Summary.Profit)
	t.Logf("SINGLE_DETAIL id=1 cost=%.6f unselected_writes=%d aggregate_cost=%.6f", selectedCost, unrelated, report.Summary.EstimatedCost)
}

func TestProfitRecalculationPostgresRejectsMissingOrOutOfScopeSelection(t *testing.T) {
	for _, id := range []int64{3, 4, 5, 9999} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			db := newProfitRecalculationPostgresFixture(t)
			input := recalculationTestInput()
			input.Scope.Multiplier = ""
			input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: id, Multiplier: "0.5"}}
			_, err := (&usageLogRepository{sql: db, db: db}).PreviewProfitRecalculation(context.Background(), input)
			require.Equal(t, 409, infraerrors.Code(err))
			var previews, costs int
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculations`).Scan(&previews))
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&costs))
			require.Zero(t, previews)
			require.Zero(t, costs)
		})
	}
}

func TestProfitRecalculationPostgresSelectedDetailStillRequiresFreshPreview(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	ctx := context.Background()
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.Items = []usagestats.ProfitRecalculationRate{{UsageLogID: 1, Multiplier: "0.5"}}
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE usage_logs SET actual_cost=401 WHERE id=1`)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.Equal(t, 409, infraerrors.Code(err))
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&count))
	require.Zero(t, count)
}
