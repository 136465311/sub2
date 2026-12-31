package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const handlerProfitPreviewID = "9d1b330e-198a-48cc-9d0d-3d0d8c7fb6c6"

type profitRecalculationHandlerRepository struct {
	service.UsageLogRepository
	inputs       []usagestats.ProfitRecalculationInput
	confirmID    string
	confirmActor int64
	err          error
}

func (r *profitRecalculationHandlerRepository) PreviewProfitRecalculation(_ context.Context, input usagestats.ProfitRecalculationInput) (*usagestats.ProfitRecalculationPreview, error) {
	r.inputs = append(r.inputs, input)
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitRecalculationPreview{ID: handlerProfitPreviewID, Scope: input.Scope, MatchedRecords: 2, Revenue: 1000, OldCost: 700, OldProfit: 300, NewCost: 600, NewProfit: 400, CostDelta: -100, ProfitDelta: 100}, nil
}

func (r *profitRecalculationHandlerRepository) ConfirmProfitRecalculation(_ context.Context, id string, actor int64) (*usagestats.ProfitRecalculationPreview, error) {
	r.confirmID, r.confirmActor = id, actor
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitRecalculationPreview{ID: id, Confirmed: true}, nil
}

func serveProfitRecalculationRequest(repo *profitRecalculationHandlerRepository, body string, actor int64, confirm bool) *httptest.ResponseRecorder {
	handler := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
	router := gin.New()
	router.POST("/profit", func(c *gin.Context) {
		if actor > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: actor})
		}
		if confirm {
			handler.ConfirmProfitRecalculation(c)
		} else {
			handler.PreviewProfitRecalculation(c)
		}
	})
	request := httptest.NewRequest(http.MethodPost, "/profit", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestUsageHandlerPreviewProfitRecalculationUsesAuthenticatedActor(t *testing.T) {
	repo := &profitRecalculationHandlerRepository{}
	response := serveProfitRecalculationRequest(repo, `{"start_date":"2026-12-01","end_date":"2026-12-10","timezone":"Asia/Shanghai","user_id":7,"group_id":31,"multiplier":"0.6","created_by":999}`, 9, false)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Len(t, repo.inputs, 1)
	require.Equal(t, int64(9), repo.inputs[0].CreatedBy)
	require.Equal(t, int64(7), repo.inputs[0].Scope.UserID)
	require.Equal(t, int64(31), repo.inputs[0].Scope.GroupID)
	require.Equal(t, "0.600000", repo.inputs[0].Scope.Multiplier)
	var body struct {
		Data usagestats.ProfitRecalculationPreview `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, handlerProfitPreviewID, body.Data.ID)
	require.Equal(t, float64(600), body.Data.NewCost)
	require.False(t, body.Data.Confirmed)
	require.Empty(t, repo.confirmID, "preview must not invoke confirmation")
}

func TestUsageHandlerProfitRecalculationRejectsUnauthenticatedRequests(t *testing.T) {
	for _, confirm := range []bool{false, true} {
		repo := &profitRecalculationHandlerRepository{}
		response := serveProfitRecalculationRequest(repo, `{}`, 0, confirm)
		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.Empty(t, repo.inputs)
		require.Empty(t, repo.confirmID)
	}
}

func TestUsageHandlerPreviewProfitRecalculationRejectsUnsafeBodies(t *testing.T) {
	for _, body := range []string{
		`{`, `{}`, `null`,
		`{"start_date":"2026-12-01","end_date":"2026-12-10","multiplier":"0.6"}`,
		`{"start_date":"2026-02-30","end_date":"2026-12-10","user_id":7,"multiplier":"0.6"}`,
		`{"start_date":"2026-12-01","end_date":"2026-12-10","group_id":31,"multiplier":0.6}`,
		`{"start_date":"2026-12-01","end_date":"2026-12-10","group_id":31,"multiplier":"0.1234567"}`,
		`{"start_date":"2026-12-01","end_date":"2026-12-10","group_id":-31,"multiplier":"0.6"}`,
		`{"start_date":"2026-12-01","end_date":"2026-12-10","user_id":7,"timezone":"invalid","multiplier":"0.6"}`,
	} {
		t.Run(body, func(t *testing.T) {
			repo := &profitRecalculationHandlerRepository{}
			response := serveProfitRecalculationRequest(repo, body, 9, false)
			require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
			require.Empty(t, repo.inputs)
		})
	}
}

func TestUsageHandlerConfirmProfitRecalculationIgnoresClientAmountsAndActor(t *testing.T) {
	repo := &profitRecalculationHandlerRepository{}
	response := serveProfitRecalculationRequest(repo, `{"preview_id":"`+handlerProfitPreviewID+`","created_by":999,"multiplier":"0","new_cost":0,"user_id":888}`, 9, true)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, handlerProfitPreviewID, repo.confirmID)
	require.Equal(t, int64(9), repo.confirmActor)
	require.Empty(t, repo.inputs)
	require.Contains(t, response.Body.String(), `"confirmed":true`)
}

func TestUsageHandlerConfirmProfitRecalculationRejectsInvalidPreviewIDs(t *testing.T) {
	for _, body := range []string{`{`, `{}`, `{"preview_id":7}`, `{"preview_id":"invalid"}`} {
		repo := &profitRecalculationHandlerRepository{}
		response := serveProfitRecalculationRequest(repo, body, 9, true)
		require.Equal(t, http.StatusBadRequest, response.Code)
		require.Empty(t, repo.confirmID)
	}
}

func TestUsageHandlerProfitRecalculationPropagatesStaleConflict(t *testing.T) {
	repo := &profitRecalculationHandlerRepository{err: infraerrors.Conflict("PROFIT_PREVIEW_STALE", "Usage changed; preview again")}
	response := serveProfitRecalculationRequest(repo, `{"preview_id":"`+handlerProfitPreviewID+`"}`, 9, true)
	require.Equal(t, http.StatusConflict, response.Code)
	require.Contains(t, response.Body.String(), "PROFIT_PREVIEW_STALE")
}
