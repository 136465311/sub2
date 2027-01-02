package repository

import "fmt"

// The correction overlay belongs only to profit analysis. It never changes a
// request's charged amount, its recorded prices, or the account configuration.
// Callers join usage_profit_costs as pc and this latest-matching rule as pcr.
// Resolve rules into disjoint time/usage-ID cells once per pair. The old
// per-request LATERAL lookup (including the array variant) sorts or enumerates
// rules millions of times for a large report, even with only a few saved rules.
// Within a time span, each rule covers an ID prefix. Newer prefixes are removed
// with a running maximum, so the ordinary LEFT JOIN matches at most one cell.
// The optional window is a pair of trusted SQL expressions, not user input.
func profitCorrectionJoinSQL(alias string, window ...string) string {
	start, end := "'-infinity'::timestamptz", "'infinity'::timestamptz"
	if len(window) == 2 {
		start, end = window[0], window[1]
	}
	return fmt.Sprintf(` LEFT JOIN (
	 WITH candidate_rules AS MATERIALIZED (
	  SELECT id,user_id,group_id,start_time,end_time,multiplier,
	   CASE WHEN applies_to_future THEN 9223372036854775807::bigint ELSE snapshot_max_id END AS through_id
	  FROM profit_analysis_corrections
	  WHERE start_time<%[3]s AND (end_time IS NULL OR end_time>%[2]s)
	 ), boundaries AS (
	  SELECT user_id,group_id,GREATEST(start_time,%[2]s) AS boundary_time FROM candidate_rules
	  UNION
	  SELECT user_id,group_id,LEAST(COALESCE(end_time,%[3]s),%[3]s) AS boundary_time FROM candidate_rules
	 ), spans AS (
	  SELECT user_id,group_id,boundary_time AS start_time,
	   LEAD(boundary_time) OVER(PARTITION BY user_id,group_id ORDER BY boundary_time) AS end_time
	  FROM boundaries
	 ), ranked AS (
	  SELECT s.user_id,s.group_id,s.start_time,s.end_time,r.id,r.multiplier,r.through_id,
	   COALESCE(MAX(r.through_id) OVER(PARTITION BY s.user_id,s.group_id,s.start_time
	    ORDER BY r.id DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS after_id
	  FROM spans s JOIN candidate_rules r ON r.user_id=s.user_id
	   AND r.group_id IS NOT DISTINCT FROM s.group_id
	   AND r.start_time<=s.start_time AND (r.end_time IS NULL OR s.start_time<r.end_time)
	  WHERE s.end_time IS NOT NULL AND s.start_time<s.end_time
	 ) SELECT * FROM ranked WHERE after_id<through_id
	) pcr ON pcr.user_id=%[1]s.user_id AND pcr.group_id IS NOT DISTINCT FROM %[1]s.group_id
	 AND %[1]s.created_at>=pcr.start_time AND %[1]s.created_at<pcr.end_time
	 AND %[1]s.id>pcr.after_id AND %[1]s.id<=pcr.through_id `, alias, start, end)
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
