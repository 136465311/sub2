package repository

import (
	"context"
	"database/sql"
	"fmt"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

// ListProfitRecalculationDetails reads actual paid usage details. It does not
// create a preview, update costs, or substitute an account multiplier for a
// consumption-based multiplier entered by the administrator.
func (r *usageLogRepository) ListProfitRecalculationDetails(ctx context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationDetails, error) {
	if input.CreatedBy <= 0 || (input.Scope.UserID <= 0 && input.Scope.GroupID <= 0) || !input.StartTime.Before(input.EndTime) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "A bounded interval and a specific user or group are required")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 || page > 10000000 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_PAGE", "Page size must not exceed 100")
	}
	conditions := []string{"ul.actual_cost > 0", "ul.created_at >= $1", "ul.created_at < $2"}
	args := []any{input.StartTime, input.EndTime}
	if input.Scope.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.user_id = $%d", len(args)+1))
		args = append(args, input.Scope.UserID)
	}
	if input.Scope.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.group_id = $%d", len(args)+1))
		args = append(args, input.Scope.GroupID)
	}
	where := buildWhere(conditions)
	var q sqlExecutor = r.sql
	db := r.db
	if db == nil {
		db, _ = r.sql.(*sql.DB)
	}
	// A stable read snapshot makes the count and the requested page consistent
	// even while new usage arrives. SQL mocks may use the non-transaction branch.
	var tx *sql.Tx
	if db != nil {
		var err error
		tx, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		q = tx
	}
	result := &usagestats.ProfitRecalculationDetails{Items: make([]usagestats.ProfitRecalculationDetail, 0), Page: page, PageSize: pageSize}
	if err := scanSingleRow(ctx, q, `SELECT COUNT(*) FROM usage_logs ul `+where, args, &result.Total); err != nil {
		return nil, err
	}
	query := `SELECT ul.id, ul.created_at, ul.user_id, COALESCE(u.email,''), ul.group_id, COALESCE(g.name,''),
		` + resolveModelDimensionExpressionWithAlias(usagestats.ModelSourceRequested, "ul") + `,
		ul.actual_cost,
		CASE WHEN pc.cost IS NOT NULL THEN pc.cost
		 WHEN COALESCE(NULLIF(ul.billing_mode,''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image'
		  AND ul.account_stats_cost IS NULL THEN 0
		 ELSE COALESCE(ul.account_stats_cost,ul.total_cost) * COALESCE(ul.account_rate_multiplier,1) END,
		(pc.cost IS NOT NULL OR NOT (COALESCE(NULLIF(ul.billing_mode,''), CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END) = 'image' AND ul.account_stats_cost IS NULL))
		FROM usage_logs ul
		LEFT JOIN usage_profit_costs pc ON pc.usage_log_id=ul.id
		LEFT JOIN users u ON u.id=ul.user_id
		LEFT JOIN groups g ON g.id=ul.group_id ` + where +
		fmt.Sprintf(` ORDER BY ul.created_at DESC, ul.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pageSize, int64(page-1)*int64(pageSize))
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var detail usagestats.ProfitRecalculationDetail
		var groupID sql.NullInt64
		if err := rows.Scan(&detail.UsageLogID, &detail.CreatedAt, &detail.UserID, &detail.UserEmail, &groupID, &detail.GroupName, &detail.Model, &detail.Revenue, &detail.Cost, &detail.CostKnown); err != nil {
			return nil, err
		}
		if groupID.Valid {
			value := groupID.Int64
			detail.GroupID = &value
		}
		if detail.CostKnown {
			detail.Profit = detail.Revenue - detail.Cost
		}
		result.Items = append(result.Items, detail)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return result, nil
}
