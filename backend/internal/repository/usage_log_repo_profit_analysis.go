package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

type profitAnalysisRow struct {
	dimension                 string
	key                       string
	label                     string
	requests                  int64
	revenue                   float64
	estimatedCost             float64
	profit                    float64
	margin                    float64
	costCoverage              float64
	imageCount                int64
	unpricedImageRequests     int64
	unpricedImageRevenue      float64
	imageCostOverrideRequests int64
}

// GetProfitAnalysis aggregates customer usage revenue and estimated account costs.
func (r *usageLogRepository) GetProfitAnalysis(ctx context.Context, filters usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error) {
	conditions := []string{"ul.actual_cost > 0", "ul.created_at >= $1", "ul.created_at < $2"}
	args := []any{filters.StartTime, filters.EndTime}
	timezoneName := strings.TrimSpace(filters.Timezone)
	if timezoneName == "" {
		timezoneName = timezone.Location().String()
	}
	timezoneParam := len(args) + 1
	args = append(args, timezoneName)

	if filters.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.user_id = $%d", len(args)+1))
		args = append(args, filters.UserID)
	}
	if filters.AccountID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.account_id = $%d", len(args)+1))
		args = append(args, filters.AccountID)
	}
	if filters.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.group_id = $%d", len(args)+1))
		args = append(args, filters.GroupID)
	}
	if model := strings.TrimSpace(filters.Model); model != "" {
		conditions = append(conditions, fmt.Sprintf("%s = $%d", resolveModelDimensionExpressionWithAlias(usagestats.ModelSourceRequested, "ul"), len(args)+1))
		args = append(args, model)
	}
	if filters.BillingType != nil {
		conditions = append(conditions, fmt.Sprintf("ul.billing_type = $%d", len(args)+1))
		args = append(args, *filters.BillingType)
	}

	imageGroupParam := len(args) + 1
	args = append(args, filters.ImageGroupID)
	imageCostParam := len(args) + 1
	imageCost := 0.0
	if filters.ImageCostPerImage != nil {
		imageCost = *filters.ImageCostPerImage
	}
	args = append(args, imageCost)

	// Match usage-list image detection for historical rows without a billing mode.
	// Explicit token/video modes must retain their original cost handling.
	query := fmt.Sprintf(`
		WITH scoped AS (
			SELECT
				(ul.created_at AT TIME ZONE $%d)::date AS usage_day,
				ul.account_id,
				ul.user_id,
				ul.group_id,
				%s AS model,
				COALESCE(ul.actual_cost, 0) AS revenue,
				CASE
					WHEN pcr.multiplier IS NOT NULL AND %s THEN %s*pcr.multiplier
					WHEN pc.cost IS NOT NULL THEN pc.cost
					WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
						AND COALESCE(ul.group_id, 0) = $%d AND $%d::numeric > 0 THEN
						GREATEST(COALESCE(ul.image_count, 0), 0) * $%d::numeric * COALESCE(ul.account_rate_multiplier, 1)
					WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image' AND ul.account_stats_cost IS NULL THEN 0
					ELSE COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)
				END AS estimated_cost,
				CASE
					WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
						AND ul.account_stats_cost IS NULL
						AND pc.cost IS NULL
						AND NOT (COALESCE(ul.group_id, 0) = $%d AND $%d::numeric > 0)
					THEN 1 ELSE 0
				END AS unpriced_image,
				CASE
					WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
						AND pc.cost IS NULL
						AND (pcr.multiplier IS NULL OR ul.account_stats_cost IS NULL)
						AND COALESCE(ul.group_id, 0) = $%d AND $%d::numeric > 0
					THEN 1 ELSE 0
				END AS image_cost_override_applied,
				CASE WHEN COALESCE(NULLIF(ul.billing_mode, ''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
					THEN GREATEST(COALESCE(ul.image_count, 0), 0) ELSE 0 END AS image_count
			FROM usage_logs ul
			LEFT JOIN usage_profit_costs pc ON pc.usage_log_id = ul.id
			%s
			%s
		), covered AS (
			SELECT *, CASE WHEN unpriced_image = 1 THEN 0 ELSE revenue END AS covered_revenue
			FROM scoped
		), atomic AS MATERIALIZED (
			SELECT usage_day,account_id,user_id,group_id,model,
				COUNT(*) AS requests,SUM(revenue) AS revenue,SUM(estimated_cost) AS estimated_cost,
				SUM(covered_revenue) AS covered_revenue,SUM(image_count) AS image_count,
				SUM(unpriced_image) AS unpriced_image,
				SUM(revenue) FILTER (WHERE unpriced_image = 1) AS unpriced_image_revenue,
				SUM(image_cost_override_applied) AS image_cost_override_applied
			FROM covered GROUP BY usage_day,account_id,user_id,group_id,model
		), labeled AS (
			SELECT atomic.*,COALESCE(a.name,'') AS account_name,
				COALESCE(u.email,'') AS user_email,COALESCE(g.name,'') AS group_name
			FROM atomic
			LEFT JOIN accounts a ON a.id=atomic.account_id
			LEFT JOIN users u ON u.id=atomic.user_id
			LEFT JOIN groups g ON g.id=atomic.group_id
		), aggregated AS (
			SELECT
				CASE
					WHEN GROUPING(usage_day) = 0 THEN 'daily'
					WHEN GROUPING(account_id) = 0 THEN 'accounts'
					WHEN GROUPING(user_id) = 0 THEN 'users'
					WHEN GROUPING(group_id) = 0 THEN 'groups'
					WHEN GROUPING(model) = 0 THEN 'models'
					ELSE 'summary'
				END AS dimension,
				COALESCE(
					CASE WHEN GROUPING(usage_day) = 0 THEN TO_CHAR(usage_day,'YYYY-MM-DD') END,
					CASE WHEN GROUPING(account_id) = 0 THEN account_id::text END,
					CASE WHEN GROUPING(user_id) = 0 THEN user_id::text END,
					CASE WHEN GROUPING(group_id) = 0 THEN group_id::text END,
					CASE WHEN GROUPING(model) = 0 THEN model END,
					''
				) AS dimension_key,
				COALESCE(
					CASE WHEN GROUPING(usage_day) = 0 THEN TO_CHAR(usage_day,'YYYY-MM-DD') END,
					CASE WHEN GROUPING(account_id) = 0 THEN account_name END,
					CASE WHEN GROUPING(user_id) = 0 THEN user_email END,
					CASE WHEN GROUPING(group_id) = 0 THEN group_name END,
					CASE WHEN GROUPING(model) = 0 THEN model END,
					''
				) AS dimension_label,
				COALESCE(SUM(requests), 0)::bigint AS requests,
				COALESCE(SUM(revenue), 0) AS revenue,
				COALESCE(SUM(estimated_cost), 0) AS estimated_cost,
				COALESCE(SUM(covered_revenue), 0) AS covered_revenue,
				COALESCE(SUM(image_count), 0) AS image_count,
				COALESCE(SUM(unpriced_image), 0) AS unpriced_image_requests,
				COALESCE(SUM(unpriced_image_revenue), 0) AS unpriced_image_revenue,
				COALESCE(SUM(image_cost_override_applied), 0) AS image_cost_override_requests
			FROM labeled
			GROUP BY GROUPING SETS (
				(),
				(usage_day),
				(account_id, account_name),
				(user_id, user_email),
				(group_id, group_name),
				(model)
			)
		), ranked AS (
			SELECT *,
				CASE WHEN revenue > 0 THEN covered_revenue / revenue ELSE 0 END AS cost_coverage,
				CASE WHEN covered_revenue > 0 THEN (covered_revenue - estimated_cost) / covered_revenue ELSE 0 END AS margin,
				covered_revenue - estimated_cost AS profit,
				ROW_NUMBER() OVER (PARTITION BY dimension ORDER BY revenue DESC, requests DESC, dimension_key ASC) AS row_rank
			FROM aggregated
		)
		SELECT dimension, dimension_key, dimension_label, requests, revenue, estimated_cost, profit, margin,
			cost_coverage, image_count, unpriced_image_requests, unpriced_image_revenue, image_cost_override_requests
		FROM ranked
		WHERE dimension IN ('summary', 'daily') OR row_rank <= 50
		ORDER BY CASE dimension WHEN 'summary' THEN 0 WHEN 'daily' THEN 1 WHEN 'accounts' THEN 2 WHEN 'users' THEN 3 WHEN 'groups' THEN 4 ELSE 5 END,
			CASE WHEN dimension = 'daily' THEN dimension_key END ASC,
			CASE WHEN dimension <> 'daily' AND dimension <> 'summary' THEN row_rank END ASC
	`,
		timezoneParam,
		resolveModelDimensionExpressionWithAlias(usagestats.ModelSourceRequested, "ul"),
		profitPricingBaseKnownSQL("ul"), profitPricingBaseSQL("ul"),
		imageGroupParam, imageCostParam, imageCostParam,
		imageGroupParam, imageCostParam,
		imageGroupParam, imageCostParam,
		profitCorrectionJoinSQL("ul", "$1::timestamptz", "$2::timestamptz"),
		buildWhere(conditions),
	)

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	response := &usagestats.ProfitAnalysisResponse{
		Daily:    make([]usagestats.ProfitAnalysisDaily, 0),
		Accounts: make([]usagestats.ProfitAnalysisAccount, 0),
		Users:    make([]usagestats.ProfitAnalysisUser, 0),
		Groups:   make([]usagestats.ProfitAnalysisGroup, 0),
		Models:   make([]usagestats.ProfitAnalysisModel, 0),
	}
	var overrideApplied bool
	for rows.Next() {
		var row profitAnalysisRow
		if err := rows.Scan(
			&row.dimension, &row.key, &row.label, &row.requests, &row.revenue, &row.estimatedCost,
			&row.profit, &row.margin, &row.costCoverage, &row.imageCount,
			&row.unpricedImageRequests, &row.unpricedImageRevenue, &row.imageCostOverrideRequests,
		); err != nil {
			return nil, err
		}

		switch row.dimension {
		case "summary":
			response.Summary = usagestats.ProfitAnalysisSummary{
				Requests:                 row.requests,
				Revenue:                  row.revenue,
				EstimatedCost:            row.estimatedCost,
				Profit:                   row.profit,
				Margin:                   row.margin,
				CostCoverage:             row.costCoverage,
				UnpricedImageRequests:    row.unpricedImageRequests,
				UnpricedImageRevenue:     row.unpricedImageRevenue,
				ImageCostOverrideApplied: row.imageCostOverrideRequests > 0,
			}
			overrideApplied = row.imageCostOverrideRequests > 0
		case "daily":
			response.Daily = append(response.Daily, usagestats.ProfitAnalysisDaily{
				Date: row.key, Revenue: row.revenue, EstimatedCost: row.estimatedCost, Profit: row.profit,
			})
		case "accounts":
			id, _ := strconv.ParseInt(row.key, 10, 64)
			response.Accounts = append(response.Accounts, usagestats.ProfitAnalysisAccount{
				AccountID: id, AccountName: row.label,
				ProfitAnalysisMetrics: profitAnalysisMetrics(row),
			})
		case "users":
			id, _ := strconv.ParseInt(row.key, 10, 64)
			response.Users = append(response.Users, usagestats.ProfitAnalysisUser{
				UserID: id, Email: row.label,
				ProfitAnalysisMetrics: profitAnalysisMetrics(row),
			})
		case "groups":
			id, _ := strconv.ParseInt(row.key, 10, 64)
			response.Groups = append(response.Groups, usagestats.ProfitAnalysisGroup{
				GroupID: id, GroupName: row.label,
				ProfitAnalysisMetrics: profitAnalysisMetrics(row),
			})
		case "models":
			response.Models = append(response.Models, usagestats.ProfitAnalysisModel{
				Model:                 row.key,
				ProfitAnalysisMetrics: profitAnalysisMetrics(row),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := r.applyProfitAdjustments(ctx, filters, response); err != nil {
		return nil, err
	}
	if filters.ImageCostPerImage != nil {
		response.CostRule = &usagestats.ProfitAnalysisCostRule{
			Type: "manual_image_unit_cost", GroupID: filters.ImageGroupID,
			CostPerImage: *filters.ImageCostPerImage, Applied: overrideApplied,
		}
	}
	return response, nil
}

func profitAnalysisMetrics(row profitAnalysisRow) usagestats.ProfitAnalysisMetrics {
	return usagestats.ProfitAnalysisMetrics{
		Requests: row.requests, Revenue: row.revenue, EstimatedCost: row.estimatedCost,
		Profit: row.profit, Margin: row.margin, CostCoverage: row.costCoverage, ImageCount: row.imageCount,
	}
}

var _ interface {
	GetProfitAnalysis(context.Context, usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error)
} = (*usageLogRepository)(nil)
