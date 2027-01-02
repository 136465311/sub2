package repository

import (
	"context"
	"database/sql"
	"fmt"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

// ListProfitRecalculationGroups aggregates the complete filter before pagination.
// Models and individual requests never create separate rows for the same pair.
func (r *usageLogRepository) ListProfitRecalculationGroups(ctx context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationGroups, error) {
	futureOngoing := input.Scope.StartAt != "" && input.Scope.Ongoing && !input.StartTime.Before(input.EndTime)
	if input.CreatedBy <= 0 || (input.Scope.UserID <= 0 && input.Scope.GroupID <= 0) || (!input.StartTime.Before(input.EndTime) && !futureOngoing) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "A bounded interval and a specific user or group are required")
	}
	if page < 1 || page > 1000000 || pageSize < 1 || pageSize > 100 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_PAGE", "Invalid group pagination")
	}
	if futureOngoing {
		return &usagestats.ProfitRecalculationGroups{Items: make([]usagestats.ProfitRecalculationGroup, 0), Page: page, PageSize: pageSize}, nil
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
	result := &usagestats.ProfitRecalculationGroups{Items: make([]usagestats.ProfitRecalculationGroup, 0), Page: page, PageSize: pageSize}
	if err := scanSingleRow(ctx, q, `SELECT COUNT(*) FROM (SELECT ul.user_id,ul.group_id FROM usage_logs ul `+where+` GROUP BY ul.user_id,ul.group_id) grouped`, args, &result.Total); err != nil {
		return nil, err
	}
	query := `WITH grouped AS (
	 SELECT ul.user_id,ul.group_id,COUNT(*) AS request_count,MAX(ul.id) AS snapshot_max_id,MIN(ul.created_at) AS first_created_at,MAX(ul.created_at) AS last_created_at,
	 SUM(ul.actual_cost) AS revenue,
	 SUM(COALESCE(ul.account_stats_cost,ul.total_cost)) AS upstream_base,
	 BOOL_AND(NOT (COALESCE(NULLIF(ul.billing_mode,''),CASE WHEN ul.image_count > 0 THEN 'image' ELSE 'token' END)='image' AND ul.account_stats_cost IS NULL)) AS upstream_base_known,
	 SUM(` + profitEffectiveCostSQL("ul") + `) AS cost,
	 BOOL_AND(` + profitEffectiveCostKnownSQL("ul") + `) AS cost_known
	 FROM usage_logs ul LEFT JOIN usage_profit_costs pc ON pc.usage_log_id=ul.id ` + profitCorrectionJoinSQL("ul", "$1::timestamptz", "$2::timestamptz") + where + `
	 GROUP BY ul.user_id,ul.group_id)
	 SELECT x.user_id,COALESCE(u.email,''),x.group_id,COALESCE(g.name,''),x.request_count,x.snapshot_max_id,x.first_created_at,x.last_created_at,x.revenue,x.revenue::text,x.cost,x.cost::text,x.cost_known,x.upstream_base,x.upstream_base::text,x.upstream_base_known
	 FROM grouped x LEFT JOIN users u ON u.id=x.user_id LEFT JOIN groups g ON g.id=x.group_id
	 ORDER BY x.last_created_at DESC,x.user_id,x.group_id NULLS FIRST` + fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pageSize, int64(page-1)*int64(pageSize))
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item usagestats.ProfitRecalculationGroup
		var group sql.NullInt64
		if err := rows.Scan(&item.UserID, &item.UserEmail, &group, &item.GroupName, &item.RequestCount, &item.SnapshotMaxID, &item.FirstCreatedAt, &item.LastCreatedAt, &item.Revenue, &item.RevenueExact, &item.Cost, &item.CostExact, &item.CostKnown, &item.UpstreamBaseCost, &item.UpstreamBaseCostExact, &item.UpstreamBaseKnown); err != nil {
			return nil, err
		}
		if item.SnapshotMaxID <= 0 || item.SnapshotMaxID > 9007199254740991 {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_SNAPSHOT", "Usage snapshot exceeds the supported safe integer range")
		}
		if group.Valid {
			value := group.Int64
			item.GroupID = &value
		}
		item.GroupKey = profitRecalculationGroupKey(item.UserID, item.GroupID)
		if item.CostKnown {
			item.Profit = item.Revenue - item.Cost
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := loadProfitGroupUpstreamRates(ctx, q, input, result); err != nil {
		return nil, err
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func profitRecalculationGroupKey(userID int64, groupID *int64) string {
	if groupID == nil {
		return fmt.Sprintf("%d:null", userID)
	}
	return fmt.Sprintf("%d:%d", userID, *groupID)
}
