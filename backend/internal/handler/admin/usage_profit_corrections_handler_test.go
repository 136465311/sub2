package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type profitCorrectionHandlerRepository struct {
	service.UsageLogRepository
	inputs []usagestats.ProfitCorrectionSaveInput
}

func (r *profitCorrectionHandlerRepository) SaveProfitCorrections(_ context.Context, input usagestats.ProfitCorrectionSaveInput) (*usagestats.ProfitCorrectionSaveResult, error) {
	r.inputs = append(r.inputs, input)
	return &usagestats.ProfitCorrectionSaveResult{RequestID: input.Request.RequestID, SavedGroups: 1, MatchedRecords: 162417, NewCost: "45090.920365", NewProfit: "6441.824450"}, nil
}

const profitCorrectionValidJSON = `{"request_id":"9d1b330e-198a-48cc-9d0d-3d0d8c7fb6c6","scope":{"start_date":"2026-12-01","end_date":"2026-12-01","timezone":"UTC","user_id":7,"group_id":31,"rate_basis":"upstream","group_rates":[{"user_id":7,"group_id":31,"multiplier":"2.45"}]},"expected_groups":[{"user_id":7,"group_id":31,"snapshot_max_id":162417,"request_count":162417,"revenue":"51532.744815","base_cost":"18404.457292","cost":"47851.58896"}]}`

func serveProfitCorrection(t *testing.T, repo *profitCorrectionHandlerRepository, body string, actor int64) *httptest.ResponseRecorder {
	t.Helper()
	h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
	router := gin.New()
	router.POST("/save", func(c *gin.Context) {
		if actor > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: actor})
		}
		h.SaveProfitCorrections(c)
	})
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/save", strings.NewReader(body)))
	return res
}
func TestUsageHandlerSaveProfitCorrectionsDirectAndAuthenticated(t *testing.T) {
	repo := &profitCorrectionHandlerRepository{}
	res := serveProfitCorrection(t, repo, profitCorrectionValidJSON, 9)
	require.Equal(t, 200, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"saved_groups":1`)
	require.Len(t, repo.inputs, 1)
	require.Equal(t, int64(9), repo.inputs[0].CreatedBy)
}
func TestUsageHandlerSaveProfitCorrectionsRejectsUnsafeBodies(t *testing.T) {
	for _, body := range []string{`{}`, profitCorrectionValidJSON + ` {}`, strings.Replace(profitCorrectionValidJSON, `"request_id":`, `"forged":1,"request_id":`, 1), strings.Replace(profitCorrectionValidJSON, `"multiplier":"2.45"`, `"multiplier":2.45`, 1), strings.Replace(profitCorrectionValidJSON, `"cost":"47851.58896"`, `"cost":"-1"`, 1)} {
		repo := &profitCorrectionHandlerRepository{}
		res := serveProfitCorrection(t, repo, body, 9)
		require.Equal(t, 400, res.Code, res.Body.String())
		require.Empty(t, repo.inputs)
	}
	repo := &profitCorrectionHandlerRepository{}
	res := serveProfitCorrection(t, repo, profitCorrectionValidJSON, 0)
	require.Equal(t, 401, res.Code)
	require.Empty(t, repo.inputs)
}
