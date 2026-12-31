package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProfitRecalculationsMigration(t *testing.T) {
	content, err := FS.ReadFile("256_profit_recalculations.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	for _, expected := range []string{
		"CREATE TABLE IF NOT EXISTS profit_recalculations", "scope JSONB NOT NULL", "fingerprint TEXT NOT NULL",
		"expires_at TIMESTAMPTZ NOT NULL", "confirmed_at TIMESTAMPTZ",
		"CREATE TABLE IF NOT EXISTS usage_profit_costs", "usage_log_id BIGINT PRIMARY KEY",
		"CREATE TABLE IF NOT EXISTS profit_recalculation_items", "old_override_cost NUMERIC(20,6)", "old_batch_id UUID",
		"PRIMARY KEY (batch_id, usage_log_id)",
	} {
		require.Contains(t, sql, expected)
	}
	require.NotContains(t, sql, "UPDATE usage_logs")
	require.NotContains(t, sql, "UPDATE users")
}
