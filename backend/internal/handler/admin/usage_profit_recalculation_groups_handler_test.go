package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func (r *profitRecalculationHandlerRepository) ListProfitRecalculationGroups(_ context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationGroups, error) {
	r.listed = append(r.listed, input)
	r.listPage, r.listPageSize = page, pageSize
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitRecalculationGroups{Items: []usagestats.ProfitRecalculationGroup{{GroupKey: "7:31", UserID: 7, RequestCount: 25, Revenue: 1000, RevenueExact: "1000.0000000000"}}, Total: 1, Page: page, PageSize: pageSize}, nil
}

func TestUsageHandlerProfitRecalculationGroupsReadsTotalsAndRejectsSnapshot(t *testing.T) {
	for _, tc := range []struct {
		query  string
		actor  int64
		status int
	}{
		{"start_date=2026-12-01&end_date=2026-12-01&timezone=UTC&user_id=7", 9, 200},
		{"start_date=2026-12-01&end_date=2026-12-01&user_id=7&snapshot_max_id=0", 9, 400},
		{"start_date=2026-12-01&end_date=2026-12-01&user_id=7&group_rates=", 9, 400},
		{"start_date=2026-12-01&end_date=2026-12-01&user_id=7&page=0", 9, 400},
		{"start_date=2026-12-01&end_date=2026-12-01&user_id=7", 0, 401},
	} {
		repo := &profitRecalculationHandlerRepository{}
		h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
		router := gin.New()
		router.GET("/groups", func(c *gin.Context) {
			if tc.actor > 0 {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: tc.actor})
			}
			h.ListProfitRecalculationGroups(c)
		})
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/groups?"+tc.query, nil))
		require.Equal(t, tc.status, res.Code, res.Body.String())
		require.Empty(t, repo.inputs)
		require.Empty(t, repo.confirmID)
		if tc.status == 200 {
			require.Contains(t, res.Body.String(), `"request_count":25`)
			require.Contains(t, res.Body.String(), `"group_key":"7:31"`)
		}
	}
}

func TestUsageHandlerProfitRecalculationGroupsPreviewRejectsClientSnapshotPresence(t *testing.T) {
	for _, value := range []string{"0", "null", "100"} {
		repo := &profitRecalculationHandlerRepository{}
		response := serveProfitRecalculationRequest(repo, `{"start_date":"2026-12-01","end_date":"2026-12-01","user_id":7,"group_rates":[{"user_id":7,"group_id":31,"multiplier":"0.5"}],"snapshot_max_id":`+value+`}`, 9, false)
		require.Equal(t, 400, response.Code, response.Body.String())
		require.Empty(t, repo.inputs)
	}
	for _, field := range []string{`"SNAPSHOT_MAX_ID":0`, `"snapshot_max_id":0,"snapshot_max_id":null`} {
		repo := &profitRecalculationHandlerRepository{}
		response := serveProfitRecalculationRequest(repo, `{"start_date":"2026-12-01","end_date":"2026-12-01","user_id":7,"group_rates":[{"user_id":7,"group_id":31,"multiplier":"0.5"}],`+field+`}`, 9, false)
		require.Equal(t, 400, response.Code, response.Body.String())
		require.Empty(t, repo.inputs)
	}
	repo := &profitRecalculationHandlerRepository{}
	response := serveProfitRecalculationRequest(repo, `{"start_date":"2026-12-01","end_date":"2026-12-01","user_id":7,"group_rates":[{"user_id":7,"group_id":null,"multiplier":"0.5"}]}`, 9, false)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Nil(t, repo.inputs[0].Scope.GroupRates[0].GroupID)
}
