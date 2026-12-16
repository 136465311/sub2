package repository

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPoolDashboardListAccessByUserUsesGrantAlias(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectQuery(regexp.QuoteMeta("SELECT g.id, g.name, pdg.allow_body")).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "allow_body"}).AddRow(7, "ccmax", true))

	access, err := NewPoolDashboardRepository(db).ListAccessByUser(context.Background(), 42)
	require.NoError(t, err)
	require.Equal(t, []service.PoolDashboardAccess{{GroupID: 7, GroupName: "ccmax", AllowBody: true}}, access)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPoolDashboardAdminRequestLookupIsScopedToGroup(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectQuery(regexp.QuoteMeta("WHERE request_id = $1 AND group_id = $2")).
		WithArgs("local-request-id", int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"upstream_request_id"}).AddRow("req_upstream"))

	requestID, found, err := (&usageLogRepository{sql: db}).FindUpstreamRequestIDInGroup(context.Background(), "local-request-id", 7)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "req_upstream", requestID)
	require.NoError(t, mock.ExpectationsWereMet())
}
