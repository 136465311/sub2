package service

import (
	"context"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func effectiveProfitCorrectionServiceRequest() usagestats.ProfitCorrectionSaveRequest {
	request := validProfitCorrectionServiceRequest()
	request.Scope.StartDate, request.Scope.EndDate = "", ""
	request.Scope.StartAt, request.Scope.Ongoing = "2026-12-01T08:00:01+08:00", true
	return request
}

func TestUsageServiceProfitEffectiveTimeNormalizesOffsetAndKeepsOngoing(t *testing.T) {
	repo := &profitCorrectionServiceRepository{}
	request := effectiveProfitCorrectionServiceRequest()
	before := time.Now().UTC()
	_, err := NewUsageService(repo, nil, nil, nil).SaveProfitCorrections(context.Background(), request, 9)
	after := time.Now().UTC()
	require.NoError(t, err)
	require.Len(t, repo.inputs, 1)
	got := repo.inputs[0]
	require.Equal(t, "2026-12-01T00:00:01Z", got.Request.Scope.StartAt)
	require.True(t, got.Request.Scope.Ongoing)
	require.Empty(t, got.Request.Scope.EndAt)
	require.True(t, !got.EndTime.Before(before) && !got.EndTime.After(after))
	require.Equal(t, "2026-12-01T00:00:01Z", got.StartTime.Format(time.RFC3339))
	require.Equal(t, "2026-12-01T08:00:01+08:00", request.Scope.StartAt, "caller input remains unchanged")

	request = effectiveProfitCorrectionServiceRequest()
	request.Scope.Ongoing = false
	request.Scope.EndAt = "2026-12-01T08:01:02+08:00"
	_, err = NewUsageService(repo, nil, nil, nil).SaveProfitCorrections(context.Background(), request, 9)
	require.NoError(t, err)
	require.Equal(t, "2026-12-01T00:01:02Z", repo.inputs[1].Request.Scope.EndAt)
	require.Equal(t, 61*time.Second, repo.inputs[1].EndTime.Sub(repo.inputs[1].StartTime))
}

func TestUsageServiceProfitEffectiveTimeRejectsAmbiguousOrInvalidInstants(t *testing.T) {
	for name, change := range map[string]func(*usagestats.ProfitRecalculationScope){
		"missing start":       func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "" },
		"naive start":         func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "2026-12-01T00:00:01" },
		"missing seconds":     func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "2026-12-01T00:00Z" },
		"fractional seconds":  func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "2026-12-01T00:00:01.000Z" },
		"invalid date":        func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "2026-02-30T00:00:01Z" },
		"invalid offset":      func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "2026-12-01T00:00:01+24:00" },
		"year zero":           func(s *usagestats.ProfitRecalculationScope) { s.StartAt = "0000-12-01T00:00:01Z" },
		"mixed date filter":   func(s *usagestats.ProfitRecalculationScope) { s.StartDate = "2026-12-01" },
		"ongoing with end":    func(s *usagestats.ProfitRecalculationScope) { s.EndAt = "2026-12-02T00:00:00Z" },
		"bounded missing end": func(s *usagestats.ProfitRecalculationScope) { s.Ongoing = false },
		"equal end":           func(s *usagestats.ProfitRecalculationScope) { s.Ongoing = false; s.EndAt = s.StartAt },
		"earlier end":         func(s *usagestats.ProfitRecalculationScope) { s.Ongoing = false; s.EndAt = "2026-12-01T00:00:00Z" },
		"fractional end":      func(s *usagestats.ProfitRecalculationScope) { s.Ongoing = false; s.EndAt = "2026-12-02T00:00:00.5Z" },
	} {
		t.Run(name, func(t *testing.T) {
			repo := &profitCorrectionServiceRepository{}
			request := effectiveProfitCorrectionServiceRequest()
			change(&request.Scope)
			_, err := NewUsageService(repo, nil, nil, nil).SaveProfitCorrections(context.Background(), request, 9)
			require.Equal(t, 400, infraerrors.Code(err))
			require.Empty(t, repo.inputs)
		})
	}
}

func TestUsageServiceProfitEffectiveTimeFutureReadAndLegacyPreviewIsolation(t *testing.T) {
	repo := &profitRecalculationServiceRepository{}
	svc := NewUsageService(repo, nil, nil, nil)
	request := effectiveProfitCorrectionServiceRequest()
	input := usagestats.ProfitRecalculationInput{Scope: request.Scope, CreatedBy: 9}
	input.Scope.StartAt = "2099-12-01T00:00:01Z"
	input.Scope.RateBasis, input.Scope.GroupRates = "", nil
	_, err := svc.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Len(t, repo.listed, 1)
	require.True(t, repo.listed[0].StartTime.After(repo.listed[0].EndTime), "future query is empty, not invalid")
	_, err = svc.PreviewProfitRecalculation(context.Background(), usagestats.ProfitRecalculationInput{Scope: request.Scope, CreatedBy: 9})
	require.Equal(t, 400, infraerrors.Code(err), "legacy preview cannot silently freeze a new ongoing rule")
	require.Empty(t, repo.inputs)
}
