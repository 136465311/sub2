package admin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUsageHandlerProfitEffectiveTimeForwardsPreciseGroupsQuery(t *testing.T) {
	for _, ongoing := range []bool{true, false} {
		repo := &profitRecalculationHandlerRepository{}
		h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
		router := gin.New()
		router.GET("/groups", func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 9})
			h.ListProfitRecalculationGroups(c)
		})
		query := url.Values{"start_at": {"2026-12-01T08:00:01+08:00"}, "timezone": {"Asia/Shanghai"}, "user_id": {"7"}}
		if ongoing {
			query.Set("ongoing", "true")
		} else {
			query.Set("ongoing", "false")
			query.Set("end_at", "2026-12-01T08:01:02+08:00")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/groups?"+query.Encode(), nil))
		require.Equal(t, 200, res.Code, res.Body.String())
		require.Len(t, repo.listed, 1)
		input := repo.listed[0]
		require.Equal(t, "2026-12-01T00:00:01Z", input.StartTime.Format(time.RFC3339))
		require.Equal(t, ongoing, input.Scope.Ongoing)
		if !ongoing {
			require.Equal(t, "2026-12-01T00:01:02Z", input.EndTime.Format(time.RFC3339))
		}
		require.Empty(t, repo.inputs)
	}
}

func TestUsageHandlerProfitEffectiveTimeRejectsRepeatedAndAmbiguousQueryFields(t *testing.T) {
	for _, query := range []string{
		"start_at=2026-12-01T00%3A00%3A01Z&ongoing=yes&user_id=7",
		"start_at=2026-12-01T00%3A00%3A01Z&ongoing=true&ongoing=false&user_id=7",
		"start_at=2026-12-01T00%3A00%3A01Z&start_at=2026-12-02T00%3A00%3A01Z&ongoing=true&user_id=7",
		"start_at=2026-12-01T00%3A00%3A01&ongoing=true&user_id=7",
		"start_at=2026-12-01T00%3A00%3A01.5Z&ongoing=true&user_id=7",
		"start_at=2026-12-01T00%3A00%3A01Z&start_date=2026-12-01&ongoing=true&user_id=7",
		"ongoing=true&user_id=7",
	} {
		repo := &profitRecalculationHandlerRepository{}
		h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
		router := gin.New()
		router.GET("/groups", func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 9})
			h.ListProfitRecalculationGroups(c)
		})
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/groups?"+query, nil))
		require.Equal(t, 400, res.Code, res.Body.String())
		require.Empty(t, repo.listed)
	}
}

func TestUsageHandlerSaveProfitEffectiveTimeWithoutLegacyPreview(t *testing.T) {
	body := strings.Replace(profitCorrectionValidJSON, `"start_date":"2026-12-01","end_date":"2026-12-01"`, `"start_at":"2026-12-01T08:00:01+08:00","ongoing":true`, 1)
	repo := &profitCorrectionHandlerRepository{}
	res := serveProfitCorrection(t, repo, body, 9)
	require.Equal(t, 200, res.Code, res.Body.String())
	require.Len(t, repo.inputs, 1)
	require.True(t, repo.inputs[0].Request.Scope.Ongoing)
	require.Empty(t, repo.inputs[0].Request.Scope.EndAt)
	require.Equal(t, "2026-12-01T00:00:01Z", repo.inputs[0].Request.Scope.StartAt)
	res = serveProfitCorrection(t, &profitCorrectionHandlerRepository{}, strings.Replace(body, `"ongoing":true`, `"ongoing":true,"end_at":"2026-12-02T00:00:00Z"`, 1), 9)
	require.Equal(t, 400, res.Code, res.Body.String())
}
