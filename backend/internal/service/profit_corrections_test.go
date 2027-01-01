package service

import (
	"context"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

type profitCorrectionServiceRepository struct {
	UsageLogRepository
	inputs []usagestats.ProfitCorrectionSaveInput
}

func (r *profitCorrectionServiceRepository) SaveProfitCorrections(_ context.Context, in usagestats.ProfitCorrectionSaveInput) (*usagestats.ProfitCorrectionSaveResult, error) {
	r.inputs = append(r.inputs, in)
	return &usagestats.ProfitCorrectionSaveResult{RequestID: in.Request.RequestID, SavedGroups: 1, MatchedRecords: 162417}, nil
}
func validProfitCorrectionServiceRequest() usagestats.ProfitCorrectionSaveRequest {
	group := int64(31)
	return usagestats.ProfitCorrectionSaveRequest{RequestID: testProfitPreviewID, Scope: usagestats.ProfitRecalculationScope{StartDate: "2026-12-01", EndDate: "2026-12-01", Timezone: "UTC", UserID: 7, GroupID: 31, RateBasis: "upstream", GroupRates: []usagestats.ProfitRecalculationGroupRate{{UserID: 7, GroupID: &group, Multiplier: " 2.45 "}}}, ExpectedGroups: []usagestats.ProfitCorrectionExpectedGroup{{UserID: 7, GroupID: &group, SnapshotMaxID: 162417, RequestCount: 162417, Revenue: "51532.744815", BaseCost: "18404.457292", Cost: "47851.58896"}}}
}
func TestUsageServiceSaveProfitCorrectionsNormalizesWithoutPreview(t *testing.T) {
	repo := &profitCorrectionServiceRepository{}
	request := validProfitCorrectionServiceRequest()
	result, err := NewUsageService(repo, nil, nil, nil).SaveProfitCorrections(context.Background(), request, 9)
	require.NoError(t, err)
	require.Equal(t, int64(162417), result.MatchedRecords)
	require.Len(t, repo.inputs, 1)
	in := repo.inputs[0]
	require.Equal(t, "2.450000", in.Request.Scope.GroupRates[0].Multiplier)
	require.Equal(t, int64(9), in.CreatedBy)
	require.Equal(t, "2026-12-01T00:00:00Z", in.StartTime.Format("2006-01-02T15:04:05Z"))
	require.Equal(t, " 2.45 ", request.Scope.GroupRates[0].Multiplier, "must not mutate caller data")
}
func TestUsageServiceSaveProfitCorrectionsRejectsInvalidInput(t *testing.T) {
	for name, change := range map[string]func(*usagestats.ProfitCorrectionSaveRequest){
		"missing request id": func(r *usagestats.ProfitCorrectionSaveRequest) { r.RequestID = "" },
		"unrestricted":       func(r *usagestats.ProfitCorrectionSaveRequest) { r.Scope.UserID = 0; r.Scope.GroupID = 0 },
		"legacy mode":        func(r *usagestats.ProfitCorrectionSaveRequest) { r.Scope.RateBasis = "" },
		"empty selection":    func(r *usagestats.ProfitCorrectionSaveRequest) { r.Scope.GroupRates = nil },
		"mixed mode": func(r *usagestats.ProfitCorrectionSaveRequest) {
			r.Scope.Items = []usagestats.ProfitRecalculationRate{}
		},
		"outside user":       func(r *usagestats.ProfitCorrectionSaveRequest) { r.Scope.GroupRates[0].UserID = 8 },
		"missing snapshot":   func(r *usagestats.ProfitCorrectionSaveRequest) { r.ExpectedGroups = nil },
		"invalid max id":     func(r *usagestats.ProfitCorrectionSaveRequest) { r.ExpectedGroups[0].SnapshotMaxID = 0 },
		"negative amount":    func(r *usagestats.ProfitCorrectionSaveRequest) { r.ExpectedGroups[0].Cost = "-1" },
		"exponent amount":    func(r *usagestats.ProfitCorrectionSaveRequest) { r.ExpectedGroups[0].Revenue = "1e20" },
		"invalid multiplier": func(r *usagestats.ProfitCorrectionSaveRequest) { r.Scope.GroupRates[0].Multiplier = "1e6" },
		"duplicate pair": func(r *usagestats.ProfitCorrectionSaveRequest) {
			r.Scope.GroupRates = append(r.Scope.GroupRates, r.Scope.GroupRates[0])
			r.ExpectedGroups = append(r.ExpectedGroups, r.ExpectedGroups[0])
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &profitCorrectionServiceRepository{}
			request := validProfitCorrectionServiceRequest()
			change(&request)
			_, err := NewUsageService(repo, nil, nil, nil).SaveProfitCorrections(context.Background(), request, 9)
			require.Equal(t, 400, infraerrors.Code(err))
			require.Empty(t, repo.inputs)
		})
	}
	repo := &profitCorrectionServiceRepository{}
	_, err := NewUsageService(repo, nil, nil, nil).SaveProfitCorrections(context.Background(), validProfitCorrectionServiceRequest(), 0)
	require.Equal(t, 401, infraerrors.Code(err))
	require.Empty(t, repo.inputs)
}
