package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type profitAnalysisHandlerRepository struct {
	service.UsageLogRepository
	filters []usagestats.ProfitAnalysisFilters
	err     error
}

func (r *profitAnalysisHandlerRepository) GetProfitAnalysis(_ context.Context, filters usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error) {
	r.filters = append(r.filters, filters)
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitAnalysisResponse{
		Daily:    []usagestats.ProfitAnalysisDaily{},
		Accounts: []usagestats.ProfitAnalysisAccount{},
		Users:    []usagestats.ProfitAnalysisUser{},
		Groups:   []usagestats.ProfitAnalysisGroup{},
		Models:   []usagestats.ProfitAnalysisModel{},
	}, nil
}

func serveProfitAnalysisRequest(repo *profitAnalysisHandlerRepository, params url.Values) *httptest.ResponseRecorder {
	usageService := service.NewUsageService(repo, nil, nil, nil)
	handler := NewUsageHandler(usageService, nil, nil, nil)
	router := gin.New()
	router.GET("/admin/usage/profit-analysis", handler.ProfitAnalysis)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/usage/profit-analysis?"+params.Encode(), nil))
	return recorder
}

func profitAnalysisRequestParams() url.Values {
	return url.Values{
		"start_date": {"2026-12-01"},
		"end_date":   {"2026-12-01"},
		"timezone":   {"Asia/Shanghai"},
	}
}

func TestUsageHandlerProfitAnalysisForwardsFractionalCostAndAllFilters(t *testing.T) {
	for _, billingType := range []string{"0", "1"} {
		t.Run("billing_type_"+billingType, func(t *testing.T) {
			repo := &profitAnalysisHandlerRepository{}
			params := profitAnalysisRequestParams()
			for name, value := range map[string]string{
				"user_id": " 11 ", "account_id": " 21 ", "group_id": " 31 ",
				"model": " banana-image ", "billing_type": " " + billingType + " ",
				"image_group_id": " 31 ", "image_cost_per_image": " 0.06 ",
			} {
				params.Set(name, value)
			}
			recorder := serveProfitAnalysisRequest(repo, params)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			require.Len(t, repo.filters, 1)
			filters := repo.filters[0]
			require.Equal(t, "Asia/Shanghai", filters.Timezone)
			require.Equal(t, "2026-12-01T00:00:00+08:00", filters.StartTime.Format(time.RFC3339))
			require.Equal(t, "2026-12-02T00:00:00+08:00", filters.EndTime.Format(time.RFC3339))
			require.Equal(t, int64(11), filters.UserID)
			require.Equal(t, int64(21), filters.AccountID)
			require.Equal(t, int64(31), filters.GroupID)
			require.Equal(t, "banana-image", filters.Model)
			require.NotNil(t, filters.BillingType)
			require.Equal(t, int8(billingType[0]-'0'), *filters.BillingType)
			require.Equal(t, int64(31), filters.ImageGroupID)
			require.NotNil(t, filters.ImageCostPerImage)
			require.InDelta(t, 0.06, *filters.ImageCostPerImage, 1e-12)

			var envelope struct {
				Code int                               `json:"code"`
				Data usagestats.ProfitAnalysisResponse `json:"data"`
			}
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
			require.Zero(t, envelope.Code)
			require.Equal(t, usagestats.ProfitAnalysisSummary{}, envelope.Data.Summary)
			require.NotNil(t, envelope.Data.Daily)
			require.NotNil(t, envelope.Data.Accounts)
			require.NotNil(t, envelope.Data.Users)
			require.NotNil(t, envelope.Data.Groups)
			require.NotNil(t, envelope.Data.Models)
			require.Nil(t, envelope.Data.CostRule)
		})
	}
}

func TestUsageHandlerProfitAnalysisWithoutOptionalFilters(t *testing.T) {
	repo := &profitAnalysisHandlerRepository{}
	recorder := serveProfitAnalysisRequest(repo, profitAnalysisRequestParams())
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Len(t, repo.filters, 1)
	filters := repo.filters[0]
	require.Zero(t, filters.UserID)
	require.Zero(t, filters.AccountID)
	require.Zero(t, filters.GroupID)
	require.Empty(t, filters.Model)
	require.Nil(t, filters.BillingType)
	require.Zero(t, filters.ImageGroupID)
	require.Nil(t, filters.ImageCostPerImage)
}

func TestUsageHandlerProfitAnalysisRejectsInvalidFilters(t *testing.T) {
	for _, tc := range []struct {
		name    string
		params  map[string]string
		message string
	}{
		{name: "unknown_timezone", params: map[string]string{"timezone": "Not/A_Timezone"}, message: "Invalid timezone"},
		{name: "invalid_start_date", params: map[string]string{"start_date": "2026-02-30"}, message: "Invalid start_date format, use YYYY-MM-DD"},
		{name: "invalid_end_date", params: map[string]string{"end_date": "not-a-date"}, message: "Invalid end_date format, use YYYY-MM-DD"},
		{name: "start_date_only", params: map[string]string{"end_date": ""}, message: "Both start_date and end_date are required"},
		{name: "end_date_only", params: map[string]string{"start_date": ""}, message: "Both start_date and end_date are required"},
		{name: "reversed_dates", params: map[string]string{"start_date": "2026-12-02"}, message: "end_date must be on or after start_date"},
		{name: "zero_user", params: map[string]string{"user_id": "0"}, message: "Invalid user_id"},
		{name: "negative_user", params: map[string]string{"user_id": "-1"}, message: "Invalid user_id"},
		{name: "malformed_user", params: map[string]string{"user_id": "one"}, message: "Invalid user_id"},
		{name: "overflow_user", params: map[string]string{"user_id": "9223372036854775808"}, message: "Invalid user_id"},
		{name: "zero_account", params: map[string]string{"account_id": "0"}, message: "Invalid account_id"},
		{name: "negative_account", params: map[string]string{"account_id": "-1"}, message: "Invalid account_id"},
		{name: "zero_group", params: map[string]string{"group_id": "0"}, message: "Invalid group_id"},
		{name: "negative_group", params: map[string]string{"group_id": "-1"}, message: "Invalid group_id"},
		{name: "malformed_billing_type", params: map[string]string{"billing_type": "balance"}, message: "Invalid billing_type"},
		{name: "overflow_billing_type", params: map[string]string{"billing_type": "128"}, message: "Invalid billing_type"},
		{name: "missing_image_cost", params: map[string]string{"image_group_id": "31"}, message: "image_group_id and image_cost_per_image must be provided together"},
		{name: "missing_image_group", params: map[string]string{"image_cost_per_image": "0.06"}, message: "image_group_id and image_cost_per_image must be provided together"},
		{name: "zero_image_group", params: map[string]string{"image_group_id": "0", "image_cost_per_image": "0.06"}, message: "Invalid image_group_id"},
		{name: "negative_image_group", params: map[string]string{"image_group_id": "-1", "image_cost_per_image": "0.06"}, message: "Invalid image_group_id"},
		{name: "overflow_image_group", params: map[string]string{"image_group_id": "9223372036854775808", "image_cost_per_image": "0.06"}, message: "Invalid image_group_id"},
		{name: "malformed_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "oops"}, message: "image_cost_per_image must be a finite value greater than zero"},
		{name: "zero_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "0"}, message: "image_cost_per_image must be a finite value greater than zero"},
		{name: "negative_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "-0.06"}, message: "image_cost_per_image must be a finite value greater than zero"},
		{name: "nan_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "NaN"}, message: "image_cost_per_image must be a finite value greater than zero"},
		{name: "positive_infinite_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "+Inf"}, message: "image_cost_per_image must be a finite value greater than zero"},
		{name: "negative_infinite_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "-Inf"}, message: "image_cost_per_image must be a finite value greater than zero"},
		{name: "overflow_image_cost", params: map[string]string{"image_group_id": "31", "image_cost_per_image": "1e309"}, message: "image_cost_per_image must be a finite value greater than zero"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &profitAnalysisHandlerRepository{}
			params := profitAnalysisRequestParams()
			for name, value := range tc.params {
				params.Set(name, value)
			}
			recorder := serveProfitAnalysisRequest(repo, params)
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			require.Empty(t, repo.filters, "invalid input must be rejected before repository execution")
			var envelope struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
			require.Equal(t, http.StatusBadRequest, envelope.Code)
			require.Equal(t, tc.message, envelope.Message)
		})
	}
}

func TestUsageHandlerProfitAnalysisParsesCalendarDaysAcrossDST(t *testing.T) {
	for _, tc := range []struct {
		name     string
		timezone string
		date     string
		start    string
		end      string
		hours    time.Duration
	}{
		{name: "shanghai", timezone: "Asia/Shanghai", date: "2026-12-01", start: "2026-12-01T00:00:00+08:00", end: "2026-12-02T00:00:00+08:00", hours: 24},
		{name: "dst_start", timezone: "America/New_York", date: "2026-03-08", start: "2026-03-08T00:00:00-05:00", end: "2026-03-09T00:00:00-04:00", hours: 23},
		{name: "dst_end", timezone: "America/New_York", date: "2026-11-01", start: "2026-11-01T00:00:00-04:00", end: "2026-11-02T00:00:00-05:00", hours: 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &profitAnalysisHandlerRepository{}
			params := url.Values{"start_date": {tc.date}, "end_date": {tc.date}, "timezone": {tc.timezone}}
			recorder := serveProfitAnalysisRequest(repo, params)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			require.Len(t, repo.filters, 1)
			filters := repo.filters[0]
			require.Equal(t, tc.start, filters.StartTime.Format(time.RFC3339))
			require.Equal(t, tc.end, filters.EndTime.Format(time.RFC3339))
			require.Equal(t, tc.hours*time.Hour, filters.EndTime.Sub(filters.StartTime))
			require.Equal(t, tc.timezone, filters.Timezone)
		})
	}
}

func TestUsageHandlerProfitAnalysisInternalErrorKeepsDetailsOutOfResponse(t *testing.T) {
	repo := &profitAnalysisHandlerRepository{err: errors.New("private database failure")}
	recorder := serveProfitAnalysisRequest(repo, profitAnalysisRequestParams())
	require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
	require.Len(t, repo.filters, 1)
	require.NotContains(t, recorder.Body.String(), "private database failure")
	var envelope struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	require.Equal(t, http.StatusInternalServerError, envelope.Code)
	require.Equal(t, "internal error", envelope.Message)
}
