package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type profitAdjustmentHandlerRepository struct {
	service.UsageLogRepository
	inputs []usagestats.CreateProfitAdjustmentInput
	err    error
}

func (r *profitAdjustmentHandlerRepository) CreateProfitAdjustment(_ context.Context, input usagestats.CreateProfitAdjustmentInput) (*usagestats.ProfitAdjustment, error) {
	r.inputs = append(r.inputs, input)
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitAdjustment{ID: 42, Date: input.Date, Amount: -5.25, Note: input.Note, CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}, nil
}

func serveProfitAdjustmentRequest(repo *profitAdjustmentHandlerRepository, body string, actor int64) *httptest.ResponseRecorder {
	handler := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
	router := gin.New()
	router.POST("/admin/usage/profit-adjustments", func(c *gin.Context) {
		if actor > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: actor})
		}
		handler.CreateProfitAdjustment(c)
	})
	request := httptest.NewRequest(http.MethodPost, "/admin/usage/profit-adjustments", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestUsageHandlerCreateProfitAdjustment(t *testing.T) {
	repo := &profitAdjustmentHandlerRepository{}
	response := serveProfitAdjustmentRequest(repo, `{"date":"2026-12-01","amount":-5.25,"note":"  支出修正  ","created_by":999}`, 7)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Len(t, repo.inputs, 1)
	require.Equal(t, int64(7), repo.inputs[0].CreatedBy, "actor must come from authenticated admin, not request")
	require.Equal(t, "-5.250000", repo.inputs[0].Amount)
	require.Equal(t, "支出修正", repo.inputs[0].Note)
	var envelope struct {
		Data usagestats.ProfitAdjustment `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope))
	require.Equal(t, int64(42), envelope.Data.ID)
	require.Equal(t, "2026-12-01", envelope.Data.Date)
	require.Equal(t, -5.25, envelope.Data.Amount)
}

func TestUsageHandlerCreateProfitAdjustmentRejectsInvalidBodies(t *testing.T) {
	for _, body := range []string{
		`{`, `{}`, `{"date":"2026-02-30","amount":1}`, `{"date":"2026-12-01","amount":0}`,
		`{"date":"2026-12-01","amount":"1"}`, `{"date":"2026-12-01","amount":null}`,
		`{"date":"2026-12-01","amount":true}`, `{"date":"2026-12-01","amount":{}}`,
		`{"date":"2026-12-01","amount":0.0000001}`, `{"date":"2026-12-01","amount":1000000000.0000001}`,
		`{"date":"2026-12-01","amount":1,"note":4}`,
	} {
		t.Run(body, func(t *testing.T) {
			repo := &profitAdjustmentHandlerRepository{}
			response := serveProfitAdjustmentRequest(repo, body, 7)
			require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
			require.Empty(t, repo.inputs)
		})
	}
}

func TestUsageHandlerCreateProfitAdjustmentRequiresAdminIdentity(t *testing.T) {
	repo := &profitAdjustmentHandlerRepository{}
	response := serveProfitAdjustmentRequest(repo, `{"date":"2026-12-01","amount":1}`, 0)
	require.Equal(t, http.StatusUnauthorized, response.Code)
	require.Empty(t, repo.inputs)
}

func TestUsageHandlerCreateProfitAdjustmentHidesDatabaseFailure(t *testing.T) {
	repo := &profitAdjustmentHandlerRepository{err: errors.New("private database failure")}
	response := serveProfitAdjustmentRequest(repo, `{"date":"2026-12-01","amount":1}`, 7)
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.NotContains(t, response.Body.String(), "private database")
}
