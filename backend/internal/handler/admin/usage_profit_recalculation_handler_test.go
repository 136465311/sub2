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
	listed       []usagestats.ProfitRecalculationInput
	listPage     int
	listPageSize int
	err          error
}

func (r *profitRecalculationHandlerRepository) ListProfitRecalculationDetails(_ context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationDetails, error) {
	r.listed = append(r.listed, input)
	r.listPage, r.listPageSize = page, pageSize
	if r.err != nil {
		return nil, r.err
	}
	groupID := int64(31)
	return &usagestats.ProfitRecalculationDetails{
		Items: []usagestats.ProfitRecalculationDetail{{UsageLogID: 42, UserID: 7, UserEmail: "customer@example.test", GroupID: &groupID, GroupName: "A", Model: "model-a", Revenue: 100, Cost: 35, Profit: 65, CostKnown: true}},
		Total: 1, Page: page, PageSize: pageSize,
	}, nil
}

func serveProfitDetailsRequest(repo *profitRecalculationHandlerRepository, query string, actor int64) *httptest.ResponseRecorder {
	handler := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
	router := gin.New()
	router.GET("/details", func(c *gin.Context) {
		if actor > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: actor})
		}
		handler.ListProfitRecalculationDetails(c)
	})
	request := httptest.NewRequest(http.MethodGet, "/details?"+query, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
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

func TestUsageHandlerPreviewProfitRecalculationAcceptsOnlySelectedRows(t *testing.T) {
	repo := &profitRecalculationHandlerRepository{}
	body := `{"start_date":"2026-12-01","end_date":"2026-12-10","timezone":"UTC","user_id":7,"group_id":31,"items":[{"usage_log_id":42,"multiplier":"0.5"},{"usage_log_id":43,"multiplier":"0.8"}],"created_by":999}`
	response := serveProfitRecalculationRequest(repo, body, 9, false)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Len(t, repo.inputs, 1)
	require.Empty(t, repo.inputs[0].Scope.Multiplier)
	require.Equal(t, int64(9), repo.inputs[0].CreatedBy)
	require.Equal(t, []usagestats.ProfitRecalculationRate{{UsageLogID: 42, Multiplier: "0.500000"}, {UsageLogID: 43, Multiplier: "0.800000"}}, repo.inputs[0].Scope.Items)
	require.Empty(t, repo.confirmID)
}

func TestUsageHandlerPreviewProfitRecalculationRejectsUnsafeRows(t *testing.T) {
	for _, suffix := range []string{
		`"items":[]`,
		`"items":[{"usage_log_id":0,"multiplier":"0.6"}]`,
		`"items":[{"usage_log_id":42,"multiplier":"0.6"},{"usage_log_id":42,"multiplier":"0.7"}]`,
		`"items":[{"usage_log_id":42,"multiplier":0.6}]`,
		`"items":[{"usage_log_id":42,"multiplier":"-0.6"}]`,
		`"items":[{"usage_log_id":42,"multiplier":"0.1234567"}]`,
		`"items":[{"usage_log_id":42,"multiplier":"0.6"}],"multiplier":"0.7"`,
	} {
		repo := &profitRecalculationHandlerRepository{}
		response := serveProfitRecalculationRequest(repo, `{"start_date":"2026-12-01","end_date":"2026-12-10","user_id":7,`+suffix+`}`, 9, false)
		require.Equal(t, 400, response.Code, response.Body.String())
		require.Empty(t, repo.inputs)
	}
}

func TestUsageHandlerListProfitRecalculationDetailsUsesReadOnlyScopedQuery(t *testing.T) {
	repo := &profitRecalculationHandlerRepository{}
	response := serveProfitDetailsRequest(repo, "start_date=2026-12-01&end_date=2026-12-10&timezone=UTC&user_id=7&group_id=31&page=2&page_size=50&created_by=999", 9)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Len(t, repo.listed, 1)
	require.Equal(t, int64(9), repo.listed[0].CreatedBy)
	require.Equal(t, int64(7), repo.listed[0].Scope.UserID)
	require.Equal(t, int64(31), repo.listed[0].Scope.GroupID)
	require.Equal(t, 2, repo.listPage)
	require.Equal(t, 50, repo.listPageSize)
	require.Empty(t, repo.inputs)
	require.Empty(t, repo.confirmID)
	var envelope struct {
		Data usagestats.ProfitRecalculationDetails `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope))
	require.Equal(t, int64(42), envelope.Data.Items[0].UsageLogID)
	require.Equal(t, 35.0, envelope.Data.Items[0].Cost)
	require.Equal(t, int64(1), envelope.Data.Total)
}

func TestUsageHandlerListProfitRecalculationDetailsValidatesPaginationAndScope(t *testing.T) {
	const valid = "start_date=2026-12-01&end_date=2026-12-10&timezone=UTC&group_id=31"
	for _, query := range []string{
		"", "start_date=2026-12-01&end_date=2026-12-10", "start_date=2026-02-30&end_date=2026-12-10&group_id=31",
		valid + "&page=0", valid + "&page=-1", valid + "&page=1.5", valid + "&page=1000001", valid + "&page=", valid + "&page=1&page=2",
		valid + "&page_size=0", valid + "&page_size=101", valid + "&page_size=NaN", valid + "&user_id=-7", valid + "&user_id=9007199254740992",
		valid + "&multiplier=0.6", valid + "&items=[]",
	} {
		repo := &profitRecalculationHandlerRepository{}
		response := serveProfitDetailsRequest(repo, query, 9)
		require.Equal(t, 400, response.Code, "query=%s body=%s", query, response.Body.String())
		require.Empty(t, repo.listed)
	}
	repo := &profitRecalculationHandlerRepository{}
	response := serveProfitDetailsRequest(repo, valid, 0)
	require.Equal(t, 401, response.Code)
	require.Empty(t, repo.listed)
	response = serveProfitDetailsRequest(repo, valid, 9)
	require.Equal(t, 200, response.Code)
	require.Equal(t, 1, repo.listPage)
	require.Equal(t, 20, repo.listPageSize)
}

func TestUsageHandlerListProfitRecalculationDetailsPropagatesReadFailure(t *testing.T) {
	repo := &profitRecalculationHandlerRepository{err: infraerrors.Conflict("PROFIT_DETAIL_CHANGED", "Read again")}
	response := serveProfitDetailsRequest(repo, "start_date=2026-12-01&end_date=2026-12-10&user_id=7", 9)
	require.Equal(t, 409, response.Code)
	require.Contains(t, response.Body.String(), "PROFIT_DETAIL_CHANGED")
	require.Empty(t, repo.inputs)
	require.Empty(t, repo.confirmID)
}
