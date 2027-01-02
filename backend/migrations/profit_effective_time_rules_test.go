package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProfitEffectiveTimeRulesMigrationPreservesOldSnapshots(t *testing.T) {
	content, err := FS.ReadFile("259_profit_effective_time_rules.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, sql, "ALTER COLUMN end_time DROP NOT NULL")
	require.Contains(t, sql, "applies_to_future BOOLEAN NOT NULL DEFAULT FALSE")
	require.Contains(t, sql, "CHECK (end_time IS NOT NULL OR applies_to_future)")
	for _, forbidden := range []string{"UPDATE usage_logs", "UPDATE users", "UPDATE accounts", "UPDATE profit_analysis_corrections"} {
		require.NotContains(t, sql, forbidden)
	}
}
