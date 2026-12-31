package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func profitDeclaredSnapshot(rate any) []byte {
	now := time.Now().UTC().Truncate(time.Second)
	data, _ := json.Marshal(map[string]any{"status": "ok", "received_at": now.Add(-time.Minute), "fresh_until": now.Add(time.Hour), "data": map[string]any{"object": "sub2api.key_billing", "schema_version": 1, "billing_scope": "token", "resolved_rate_multiplier": rate, "effective_rate_multiplier": 99, "observed_at": now.Add(-time.Minute)}})
	return data
}

func TestProfitRecalculationUpstreamDeclarationIsNotConfiguredOrInferredRate(t *testing.T) {
	rate, at := declaredProfitUpstreamMultiplier(profitDeclaredSnapshot(0.5), time.Now().UTC())
	require.NotNil(t, rate)
	require.Equal(t, "0.5", *rate)
	require.NotNil(t, at)
	for _, raw := range [][]byte{nil, []byte(`{`), []byte(`{"status":"failed"}`), profitDeclaredSnapshot("0.5"), profitDeclaredSnapshot(-1), profitDeclaredSnapshot(1000001), []byte(`{"status":"ok","received_at":"2026-12-01T00:00:00Z","fresh_until":"invalid","data":{"resolved_rate_multiplier":0.5}}`)} {
		value, observed := declaredProfitUpstreamMultiplier(raw, time.Now().UTC())
		require.Nil(t, value, string(raw))
		require.Nil(t, observed)
	}
	var expired map[string]any
	require.NoError(t, json.Unmarshal(profitDeclaredSnapshot(0.5), &expired))
	expired["fresh_until"] = time.Now().Add(-time.Second)
	raw, _ := json.Marshal(expired)
	rate, _ = declaredProfitUpstreamMultiplier(raw, time.Now().UTC())
	require.Nil(t, rate)
	zero, _ := declaredProfitUpstreamMultiplier(profitDeclaredSnapshot(0), time.Now().UTC())
	require.NotNil(t, zero)
	require.Equal(t, "0", *zero)
	for _, change := range []struct {
		key   string
		value any
	}{{"billing_scope", "account"}, {"object", "other"}, {"schema_version", 2}, {"billing_scope", nil}} {
		var snapshot map[string]any
		require.NoError(t, json.Unmarshal(profitDeclaredSnapshot(0.5), &snapshot))
		snapshot["data"].(map[string]any)[change.key] = change.value
		raw, _ := json.Marshal(snapshot)
		value, _ := declaredProfitUpstreamMultiplier(raw, time.Now().UTC())
		require.Nil(t, value)
	}
}

func TestProfitRecalculationUpstreamUsesHistoricalBaseNotCustomerConsumption(t *testing.T) {
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.RateBasis = "upstream"
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "2"}}
	items := recalculationTestItems()
	items[0].UpstreamBaseCost, items[1].UpstreamBaseCost = "140", "210"
	items[0].UpstreamBaseKnown, items[1].UpstreamBaseKnown = true, true
	preview, fingerprint, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.Equal(t, 1000.0, preview.Revenue)
	require.Equal(t, 700.0, preview.NewCost)
	require.Equal(t, 300.0, preview.NewProfit)
	require.Equal(t, "280.000000", items[0].NewCost)
	require.Equal(t, "2.000000", *items[0].NewUpstreamMultiplier)
	items[0].UpstreamBaseCost = "141"
	_, next, err := summarizeProfitRecalculation(input, items)
	require.NoError(t, err)
	require.NotEqual(t, fingerprint, next)
	items[0].UpstreamBaseKnown = false
	_, _, err = summarizeProfitRecalculation(input, items)
	require.Equal(t, 400, infraerrors.Code(err))
	input.Scope.RateBasis = "consumption"
	_, _, err = summarizeProfitRecalculation(input, items)
	require.Equal(t, 400, infraerrors.Code(err))
}

func TestProfitRecalculationUpstreamLegacyFingerprintIsUnchanged(t *testing.T) {
	type legacyItem struct {
		ID              int64
		UserID          int64
		GroupID         sql.NullInt64
		CreatedAt       time.Time
		Revenue         string
		OldCost         string
		OldCostKnown    bool
		OldOverrideCost sql.NullString
		OldBatchID      sql.NullString
		NewCost         string
	}
	items := recalculationTestItems()
	_, fingerprint, err := summarizeProfitRecalculation(recalculationTestInput(), items)
	require.NoError(t, err)
	legacy := make([]legacyItem, 0, len(items))
	for _, item := range items {
		legacy = append(legacy, legacyItem{item.ID, item.UserID, item.GroupID, item.CreatedAt, item.Revenue, item.OldCost, item.OldCostKnown, item.OldOverrideCost, item.OldBatchID, item.NewCost})
	}
	bytes, err := json.Marshal(legacy)
	require.NoError(t, err)
	expected := sha256.Sum256(bytes)
	require.Equal(t, hex.EncodeToString(expected[:]), fingerprint)
}

func TestProfitRecalculationPostgresUpstreamDeclarationPreviewPersistAndAudit(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	ctx := context.Background()
	for _, id := range []int{21, 22} {
		_, err := db.Exec(`UPDATE accounts SET extra=jsonb_build_object('upstream_billing_probe',$1::jsonb) WHERE id=$2`, string(profitDeclaredSnapshot(0.5)), id)
		require.NoError(t, err)
	}
	// The fixture's configured request multiplier is1 and cost350/consumption1000
	// is0.35; neither may replace the actual probe declaration0.5.
	repo := &usageLogRepository{db: db, sql: db}
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	listed, err := repo.ListProfitRecalculationGroups(ctx, input, 1, 20)
	require.NoError(t, err)
	row := listed.Items[0]
	require.Equal(t, 350.0, row.UpstreamBaseCost)
	require.Equal(t, "350.0000000000", row.UpstreamBaseCostExact)
	require.True(t, row.UpstreamBaseKnown)
	require.Equal(t, "0.5", *row.UpstreamMultiplierMin)
	require.Equal(t, "0.5", *row.UpstreamMultiplierMax)
	require.Equal(t, "declared", row.UpstreamRateSource)
	require.Equal(t, int64(1), row.UpstreamMultiplierCount)
	require.Zero(t, row.UpstreamMultiplierMissingRecords)
	input.Scope.RateBasis = "upstream"
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "2"}}
	preview, err := repo.PreviewProfitRecalculation(ctx, input)
	require.NoError(t, err)
	require.Equal(t, 700.0, preview.NewCost)
	require.Equal(t, 300.0, preview.NewProfit)
	var writes int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs`).Scan(&writes))
	require.Zero(t, writes)
	confirmed, err := repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	require.True(t, confirmed.Confirmed)
	retried, err := repo.ConfirmProfitRecalculation(ctx, preview.ID, 11)
	require.NoError(t, err)
	require.Equal(t, confirmed.ConfirmedAt, retried.ConfirmedAt)
	var cost, base float64
	var rates, audit, untouched int
	require.NoError(t, db.QueryRow(`SELECT SUM(cost),COUNT(*) FILTER(WHERE upstream_multiplier=2) FROM usage_profit_costs`).Scan(&cost, &rates))
	require.Equal(t, 700.0, cost)
	require.Equal(t, 2, rates)
	require.NoError(t, db.QueryRow(`SELECT SUM(upstream_base_cost),COUNT(*) FROM profit_recalculation_items WHERE old_upstream_multiplier=.5 AND new_upstream_multiplier=2`).Scan(&base, &audit))
	require.Equal(t, 350.0, base)
	require.Equal(t, 2, audit)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs WHERE usage_log_id IN(3,4,5)`).Scan(&untouched))
	require.Zero(t, untouched)
	reloaded, err := repo.ListProfitRecalculationGroups(ctx, recalculationTestInput(), 1, 20)
	require.NoError(t, err)
	require.Equal(t, "override", reloaded.Items[0].UpstreamRateSource)
	require.Equal(t, "2", *reloaded.Items[0].UpstreamMultiplierMin)
	require.Equal(t, 700.0, reloaded.Items[0].Cost)
	var declaration float64
	require.NoError(t, db.QueryRow(`SELECT (extra->'upstream_billing_probe'->'data'->>'resolved_rate_multiplier')::numeric FROM accounts WHERE id=21`).Scan(&declaration))
	require.Equal(t, 0.5, declaration)
	// Old clients keep consumption-based arithmetic and clear local upstream
	// provenance rather than claiming their consumption factor is upstream data.
	legacy, err := repo.PreviewProfitRecalculation(ctx, recalculationTestInput())
	require.NoError(t, err)
	require.Equal(t, 600.0, legacy.NewCost)
	_, err = repo.ConfirmProfitRecalculation(ctx, legacy.ID, 11)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM usage_profit_costs WHERE upstream_multiplier IS NOT NULL`).Scan(&writes))
	require.Zero(t, writes)
	var cleared int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculation_items WHERE batch_id=$1::uuid AND old_override_upstream_multiplier=2 AND new_upstream_multiplier IS NULL AND old_batch_id=$2::uuid`, legacy.ID, preview.ID).Scan(&cleared))
	require.Equal(t, 2, cleared)
	t.Logf("UPSTREAM declaration=0.5 customer_consumption=1000 pricing_base=350 new_rate=2 preview_cost=700 profit=300 preview_writes=0 confirmed_rows=%d unselected_writes=%d upstream_declaration_unchanged=0.5 legacy_cost=600", rates, untouched)
	// Additive migration remains idempotent on an existing accounting schema.
	migration, err := migrations.FS.ReadFile("257_profit_upstream_multiplier.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
}

func TestProfitRecalculationPostgresUpstreamAuditRetainsExactInputs(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	_, err := db.Exec(`ALTER TABLE usage_logs ALTER COLUMN account_stats_cost TYPE NUMERIC;
	 UPDATE usage_logs SET account_stats_cost=0.123456789012345678901 WHERE id=1`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE accounts SET extra=jsonb_build_object('upstream_billing_probe',$1::jsonb) WHERE id=21`, string(profitDeclaredSnapshot(json.Number("0.1234567890123456789"))))
	require.NoError(t, err)
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	input.Scope.RateBasis = "upstream"
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "2"}}
	repo := &usageLogRepository{db: db, sql: db}
	preview, err := repo.PreviewProfitRecalculation(context.Background(), input)
	require.NoError(t, err)
	_, err = repo.ConfirmProfitRecalculation(context.Background(), preview.ID, 11)
	require.NoError(t, err)
	var base, old string
	require.NoError(t, db.QueryRow(`SELECT upstream_base_cost::text,old_upstream_multiplier::text FROM profit_recalculation_items WHERE usage_log_id=1`).Scan(&base, &old))
	require.Equal(t, "0.123456789012345678901", base)
	require.Equal(t, "0.1234567890123456789", old)
}

func TestProfitRecalculationPostgresUpstreamMixedUnknownAndUnknownBase(t *testing.T) {
	db := newProfitRecalculationPostgresFixture(t)
	repo := &usageLogRepository{db: db, sql: db}
	input := recalculationTestInput()
	input.Scope.Multiplier = ""
	_, err := db.Exec(`UPDATE accounts SET extra=jsonb_build_object('upstream_billing_probe',$1::jsonb) WHERE id=21`, string(profitDeclaredSnapshot(0.5)))
	require.NoError(t, err)
	listed, err := repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), listed.Items[0].UpstreamMultiplierMissingRecords)
	_, err = db.Exec(`UPDATE accounts SET extra=jsonb_build_object('upstream_billing_probe',$1::jsonb) WHERE id=22`, string(profitDeclaredSnapshot(0.8)))
	require.NoError(t, err)
	listed, err = repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), listed.Items[0].UpstreamMultiplierCount)
	require.Equal(t, "0.5", *listed.Items[0].UpstreamMultiplierMin)
	require.Equal(t, "0.8", *listed.Items[0].UpstreamMultiplierMax)
	_, err = db.Exec(`UPDATE accounts SET extra='{}'`)
	require.NoError(t, err)
	listed, err = repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Nil(t, listed.Items[0].UpstreamMultiplierMin)
	require.Equal(t, "unknown", listed.Items[0].UpstreamRateSource)
	require.Equal(t, int64(2), listed.Items[0].UpstreamMultiplierMissingRecords)
	_, err = db.Exec(`UPDATE usage_logs SET billing_mode='image',image_count=1 WHERE id=1`)
	require.NoError(t, err)
	listed, err = repo.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.False(t, listed.Items[0].UpstreamBaseKnown)
	input.Scope.RateBasis = "upstream"
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 11, GroupID: profitGroupID(31), Multiplier: "2"}}
	_, err = repo.PreviewProfitRecalculation(context.Background(), input)
	require.Equal(t, 400, infraerrors.Code(err))
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM profit_recalculations`).Scan(&count))
	require.Zero(t, count)
}
