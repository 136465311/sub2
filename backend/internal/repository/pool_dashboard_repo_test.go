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
