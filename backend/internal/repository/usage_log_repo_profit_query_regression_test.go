package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestProfitAnalysisPostgresRuleCellsMatchPerRequestOracle(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	ctx := context.Background()
	_, err := db.Exec(`DELETE FROM usage_logs;
	 INSERT INTO usage_logs(id,user_id,group_id,account_id,model,actual_cost,total_cost,created_at)
	 SELECT n,11+(n%3),CASE WHEN n%7=0 THEN NULL ELSE 31+((n/3)%3) END,21,'oracle',1,0.5,
	 '2026-12-01T00:00:00Z'::timestamptz+(n%15)*interval '1 second'+
	 CASE WHEN n%4=0 THEN interval '0.000001 second' WHEN n%4=1 THEN interval '-0.000001 second' ELSE interval '0 second' END
	 FROM generate_series(1,20000)n`)
	require.NoError(t, err)
	batch := uuid.NewString()
	_, err = db.Exec(`INSERT INTO profit_analysis_correction_batches(id,created_by,payload_hash,result) VALUES($1,11,'oracle','{}')`, batch)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO profit_analysis_corrections(batch_id,user_id,group_id,start_time,end_time,snapshot_max_id,multiplier,request_count,revenue,base_cost,old_cost,new_cost,applies_to_future)
	 SELECT $1::uuid,11+(n%3),CASE WHEN n%7=0 THEN NULL ELSE 31+((n/3)%3)END,
	 '2026-12-01T00:00:00Z'::timestamptz+(n%10)*interval '1 second',
	 CASE WHEN n%5=0 THEN NULL ELSE '2026-12-01T00:00:00Z'::timestamptz+(n%10+1+n%4)*interval '1 second'END,
	 1+(n*7919)%20000,0.2+(n%30)::numeric/10,1,0,0,0,0,n%5=0 OR n%3=0
	 FROM generate_series(1,96)n`, batch)
	require.NoError(t, err)
	for _, window := range [][]string{nil, {"'2026-12-01T00:00:00Z'::timestamptz", "'2026-12-02T00:00:00Z'::timestamptz"}} {
		join := profitCorrectionJoinSQL("ul", window...)
		var requests, unique, mismatch int64
		err = db.QueryRowContext(ctx, `WITH comparison AS (
		 SELECT ul.id,expected.id AS expected_id,pcr.id AS actual_id,expected.multiplier AS expected_rate,pcr.multiplier AS actual_rate
		 FROM usage_logs ul LEFT JOIN LATERAL(
		  SELECT r.id,r.multiplier FROM profit_analysis_corrections r WHERE r.user_id=ul.user_id
		   AND r.group_id IS NOT DISTINCT FROM ul.group_id AND ul.created_at>=r.start_time
		   AND(r.end_time IS NULL OR ul.created_at<r.end_time)AND(r.applies_to_future OR ul.id<=r.snapshot_max_id)
		  ORDER BY r.id DESC LIMIT 1)expected ON TRUE `+join+`)
		 SELECT COUNT(*),COUNT(DISTINCT id),COUNT(*)FILTER(WHERE expected_id IS DISTINCT FROM actual_id OR expected_rate IS DISTINCT FROM actual_rate) FROM comparison`).Scan(&requests, &unique, &mismatch)
		require.NoError(t, err)
		require.Equal(t, int64(20000), requests)
		require.Equal(t, requests, unique, "cells must not duplicate requests")
		require.Zero(t, mismatch, "latest matching rule must match the direct per-request oracle")
	}
	t.Log("RULE_CELLS_ORACLE requests=20000 rules=96 duplicate_rows=0 rule_or_rate_mismatches=0 windowed_and_unbounded=true")
}

func TestProfitAnalysisPostgresAtomicAggregationHandlesEmptyAndMissingLabels(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{sql: db, db: db}
	input := recalculationTestInput()
	filters := usagestats.ProfitAnalysisFilters{StartTime: input.StartTime, EndTime: input.EndTime, Timezone: "Asia/Shanghai", UserID: 999}
	report, err := repo.GetProfitAnalysis(context.Background(), filters)
	require.NoError(t, err, "empty GROUPING SETS summary must not scan NULL requests into int64")
	require.Zero(t, report.Summary.Requests)
	require.Zero(t, report.Summary.Revenue)
	require.Zero(t, report.Summary.Profit)
	require.Empty(t, report.Daily)
	_, err = db.Exec(`DELETE FROM accounts WHERE id=21;DELETE FROM users WHERE id=11;DELETE FROM groups WHERE id=31`)
	require.NoError(t, err)
	filters.UserID, filters.GroupID = 11, 31
	report, err = repo.GetProfitAnalysis(context.Background(), filters)
	require.NoError(t, err)
	require.Equal(t, int64(2), report.Summary.Requests)
	require.Equal(t, 1000.0, report.Summary.Revenue)
	require.Equal(t, 350.0, report.Summary.EstimatedCost)
	require.Equal(t, 650.0, report.Summary.Profit)
	require.Len(t, report.Accounts, 2)
	require.Len(t, report.Users, 1)
	require.Empty(t, report.Users[0].Email)
	require.Len(t, report.Groups, 1)
	require.Empty(t, report.Groups[0].GroupName)
	t.Log("ATOMIC_AGGREGATION empty_requests=0 empty_profit=0 missing_labels_requests=2 revenue=1000 cost=350 profit=650")
}

type profitAnalysisCaptureExecutor struct {
	*sql.DB
	query string
	args  []any
}

func (q *profitAnalysisCaptureExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "WITH scoped AS") {
		q.query, q.args = query, append([]any(nil), args...)
	}
	return q.DB.QueryContext(ctx, query, args...)
}

// Opt in only to the specifically owned five-million-row fixture. This invokes
// the real repository method and records the exact generated SQL/arguments,
// rather than presenting a separately maintained benchmark query as production.
func TestProfitAnalysisPostgresFiveMillionSavedRuleQuery(t *testing.T) {
	if os.Getenv("PROFIT_ANALYSIS_LARGE_FIXTURE") != "profit_failure_sql_v16" {
		t.Skip("opt in to the isolated profit_failure_sql_v16 fixture")
	}
	u, err := url.Parse(os.Getenv("PROFIT_RECALCULATION_TEST_DSN"))
	require.NoError(t, err)
	if u.Hostname() != "127.0.0.1" || u.Port() != "55439" {
		t.Fatal("refusing a non-fixture PostgreSQL server")
	}
	params := u.Query()
	params.Set("search_path", "profit_failure_sql_v16")
	u.RawQuery = params.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	var count int64
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_logs`).Scan(&count))
	require.Equal(t, int64(4972809), count)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS profit_adjustments(id BIGSERIAL PRIMARY KEY,adjustment_date DATE,amount NUMERIC,note TEXT DEFAULT '',created_at TIMESTAMPTZ DEFAULT NOW())`)
	require.NoError(t, err)
	capture := &profitAnalysisCaptureExecutor{DB: db}
	repo := &usageLogRepository{sql: capture, db: db}
	start, err := time.Parse(time.RFC3339, "2026-12-04T00:00:00+08:00")
	require.NoError(t, err)
	end, err := time.Parse(time.RFC3339, "2027-01-03T00:00:00+08:00")
	require.NoError(t, err)
	imagePrice := 0.06
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	began := time.Now()
	report, err := repo.GetProfitAnalysis(ctx, usagestats.ProfitAnalysisFilters{StartTime: start, EndTime: end, Timezone: "Asia/Shanghai", ImageGroupID: 2, ImageCostPerImage: &imagePrice})
	elapsed := time.Since(began)
	require.NoError(t, err)
	require.Equal(t, count, report.Summary.Requests)
	require.Equal(t, float64(count), report.Summary.Revenue)
	require.NotNil(t, report.CostRule)
	require.True(t, report.CostRule.Applied)
	require.NotEmpty(t, capture.query)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	digest := sha256.Sum256(encoded)
	result := map[string]any{"duration_ms": elapsed.Milliseconds(), "requests": count, "summary": report.Summary, "report_sha256": hex.EncodeToString(digest[:]), "query": capture.query, "args": capture.args, "report": report}
	if output := os.Getenv("PROFIT_ANALYSIS_QUERY_CAPTURE"); output != "" {
		bytes, e := json.MarshalIndent(result, "", "  ")
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(output, bytes, 0600))
	}
	t.Logf("REAL_REPOSITORY_PROFIT_QUERY requests=%d duration_ms=%d revenue=%.6f cost=%.6f profit=%.6f report_sha256=%s", count, elapsed.Milliseconds(), report.Summary.Revenue, report.Summary.EstimatedCost, report.Summary.Profit, hex.EncodeToString(digest[:]))
}
