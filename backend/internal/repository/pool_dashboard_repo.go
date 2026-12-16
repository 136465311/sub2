package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type PoolDashboardRepository struct {
	db *sql.DB
}

func NewPoolDashboardRepository(db *sql.DB) *PoolDashboardRepository {
	return &PoolDashboardRepository{db: db}
}

var _ service.PoolDashboardGrantRepository = (*PoolDashboardRepository)(nil)

func (r *PoolDashboardRepository) ListAccessByUser(ctx context.Context, userID int64) ([]service.PoolDashboardAccess, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT g.id, g.name, pdg.allow_body
		FROM pool_dashboard_grants pdg
		JOIN groups g ON g.id = pdg.group_id AND g.deleted_at IS NULL
		JOIN users u ON u.id = pdg.user_id AND u.deleted_at IS NULL
		WHERE pdg.user_id = $1
		ORDER BY g.sort_order, g.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]service.PoolDashboardAccess, 0)
	for rows.Next() {
		var item service.PoolDashboardAccess
		if err := rows.Scan(&item.GroupID, &item.GroupName, &item.AllowBody); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PoolDashboardRepository) HasAccess(ctx context.Context, groupID, userID int64) (bool, bool, error) {
	var allowBody bool
	err := r.db.QueryRowContext(ctx, `
		SELECT pdg.allow_body
		FROM pool_dashboard_grants pdg
		JOIN groups g ON g.id = pdg.group_id AND g.deleted_at IS NULL
		JOIN users u ON u.id = pdg.user_id AND u.deleted_at IS NULL
		WHERE pdg.group_id = $1 AND pdg.user_id = $2`, groupID, userID).Scan(&allowBody)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, allowBody, nil
}

func (r *PoolDashboardRepository) ListGrantedUsers(ctx context.Context, groupID int64) ([]service.PoolDashboardGrantUser, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT u.id, u.email, u.username, pdg.allow_body
		FROM pool_dashboard_grants pdg
		JOIN users u ON u.id = pdg.user_id AND u.deleted_at IS NULL
		WHERE pdg.group_id = $1
		ORDER BY u.email, u.id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]service.PoolDashboardGrantUser, 0)
	for rows.Next() {
		var item service.PoolDashboardGrantUser
		if err := rows.Scan(&item.UserID, &item.Email, &item.Username, &item.AllowBody); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PoolDashboardRepository) ReplaceGrants(ctx context.Context, groupID int64, userIDs, allowBodyUserIDs []int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if len(userIDs) > 0 {
		var existing int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ANY($1) AND deleted_at IS NULL`, pq.Array(userIDs)).Scan(&existing); err != nil {
			return err
		}
		if existing != len(userIDs) {
			return service.ErrPoolDashboardBadGrant
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM pool_dashboard_grants WHERE group_id = $1`, groupID); err != nil {
		return err
	}
	if len(userIDs) > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO pool_dashboard_grants (group_id, user_id, allow_body, created_at, updated_at)
			SELECT $1, candidate.user_id, candidate.user_id = ANY($3), NOW(), NOW()
			FROM unnest($2::bigint[]) AS candidate(user_id)`, groupID, pq.Array(userIDs), pq.Array(allowBodyUserIDs)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *usageLogRepository) FindUpstreamRequestID(ctx context.Context, requestID string, userID, groupID int64) (string, bool, error) {
	rows, err := r.sql.QueryContext(ctx, `
		SELECT upstream_request_id
		FROM usage_logs
		WHERE request_id = $1 AND user_id = $2 AND group_id = $3
		ORDER BY created_at DESC, id DESC
		LIMIT 1`, requestID, userID, groupID)
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", false, err
		}
		return "", false, nil
	}
	var upstream sql.NullString
	if err := rows.Scan(&upstream); err != nil {
		return "", false, err
	}
	return upstream.String, true, rows.Err()
}

func (r *usageLogRepository) FindUpstreamRequestIDInGroup(ctx context.Context, requestID string, groupID int64) (string, bool, error) {
	rows, err := r.sql.QueryContext(ctx, `
		SELECT upstream_request_id
		FROM usage_logs
		WHERE request_id = $1 AND group_id = $2
		ORDER BY created_at DESC, id DESC
		LIMIT 1`, requestID, groupID)
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", false, err
		}
		return "", false, nil
	}
	var upstream sql.NullString
	if err := rows.Scan(&upstream); err != nil {
		return "", false, err
	}
	return upstream.String, true, rows.Err()
}
