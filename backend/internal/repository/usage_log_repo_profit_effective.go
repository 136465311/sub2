package repository

import "fmt"

// The correction overlay belongs only to profit analysis. It never changes a
// request's charged amount, its recorded prices, or the account configuration.
// Callers join usage_profit_costs as pc and this latest-matching rule as pcr.
func profitCorrectionJoinSQL(alias string) string {
	return fmt.Sprintf(` LEFT JOIN LATERAL (
	 SELECT rule.id,rule.multiplier FROM profit_analysis_corrections rule
	 WHERE rule.user_id=%[1]s.user_id
	  AND rule.group_id IS NOT DISTINCT FROM %[1]s.group_id
	  AND %[1]s.created_at>=rule.start_time AND %[1]s.created_at<rule.end_time
	  AND %[1]s.id<=rule.snapshot_max_id
	 ORDER BY rule.id DESC LIMIT 1
	) pcr ON TRUE `, alias)
}

func profitPricingBaseSQL(alias string) string {
	return fmt.Sprintf("COALESCE(%s.account_stats_cost,%s.total_cost)", alias, alias)
}

func profitPricingBaseKnownSQL(alias string) string {
	return fmt.Sprintf(`NOT (COALESCE(NULLIF(%[1]s.billing_mode,''),CASE WHEN %[1]s.image_count>0 THEN 'image' ELSE 'token' END)='image' AND %[1]s.account_stats_cost IS NULL)`, alias)
}

func profitEffectiveCostSQL(alias string) string {
	return `CASE WHEN pcr.multiplier IS NOT NULL AND ` + profitPricingBaseKnownSQL(alias) +
		` THEN ` + profitPricingBaseSQL(alias) + `*pcr.multiplier
	 WHEN pc.cost IS NOT NULL THEN pc.cost
	 WHEN NOT (` + profitPricingBaseKnownSQL(alias) + `) THEN 0
	 ELSE ` + profitPricingBaseSQL(alias) + `*COALESCE(` + alias + `.account_rate_multiplier,1) END`
}

func profitEffectiveCostKnownSQL(alias string) string {
	return `(pc.cost IS NOT NULL OR ` + profitPricingBaseKnownSQL(alias) + `)`
}
