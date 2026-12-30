package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProfitAdjustmentsMigration(t *testing.T) {
	content, err := FS.ReadFile("255_profit_adjustments.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS profit_adjustments")
	require.Contains(t, sql, "adjustment_date DATE NOT NULL")
	require.Contains(t, sql, "NUMERIC(16,6) NOT NULL CHECK (amount <> 0 AND amount BETWEEN -1000000000 AND 1000000000)")
	require.Contains(t, sql, "note VARCHAR(500)")
	require.Contains(t, sql, "created_by BIGINT REFERENCES users(id) ON DELETE SET NULL")
	require.Contains(t, sql, "CREATE INDEX IF NOT EXISTS idx_profit_adjustments_date")
}
