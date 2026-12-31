package service

import (
	"context"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func (r *profitRecalculationServiceRepository) ListProfitRecalculationGroups(_ context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationGroups, error) {
	r.listed = append(r.listed, input)
	r.listPage, r.listPageSize = page, pageSize
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitRecalculationGroups{Items: []usagestats.ProfitRecalculationGroup{{GroupKey: "7:31", UserID: 7, RequestCount: 25, Revenue: 1000}}, Total: 1, Page: page, PageSize: pageSize}, nil
}

func TestUsageServiceProfitRecalculationGroupsNormalizeAndReadOnly(t *testing.T) {
	repo := &profitRecalculationServiceRepository{}
	svc := NewUsageService(repo, nil, nil, nil)
	input := validProfitRecalculationInput()
	input.Scope.Multiplier = ""
	result, err := svc.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(25), result.Items[0].RequestCount)
	require.Len(t, repo.listed, 1)
	require.Empty(t, repo.inputs)
	id := int64(31)
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 7, GroupID: &id, Multiplier: " 0.5 "}}
	_, err = svc.PreviewProfitRecalculation(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, "0.500000", repo.inputs[0].Scope.GroupRates[0].Multiplier)
	_, err = svc.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.Equal(t, 400, infraerrors.Code(err))
}

func TestUsageServiceProfitRecalculationGroupsRejectUnsafeSelections(t *testing.T) {
	groupID := int64(31)
	valid := usagestats.ProfitRecalculationGroupRate{UserID: 7, GroupID: &groupID, Multiplier: "0.5"}
	for _, edit := range []func(*usagestats.ProfitRecalculationScope){
		func(s *usagestats.ProfitRecalculationScope) {
			s.GroupRates = []usagestats.ProfitRecalculationGroupRate{}
		},
		func(s *usagestats.ProfitRecalculationScope) { s.GroupRates = append(s.GroupRates, valid) },
		func(s *usagestats.ProfitRecalculationScope) { s.GroupRates[0].UserID = 8 },
		func(s *usagestats.ProfitRecalculationScope) { s.GroupRates[0].GroupID = nil },
		func(s *usagestats.ProfitRecalculationScope) { s.Multiplier = "0.5" },
		func(s *usagestats.ProfitRecalculationScope) { s.Items = []usagestats.ProfitRecalculationRate{} },
		func(s *usagestats.ProfitRecalculationScope) { s.SnapshotMaxID = 100 },
		func(s *usagestats.ProfitRecalculationScope) { s.GroupRates[0].Multiplier = "1e2" },
	} {
		input := validProfitRecalculationInput()
		input.Scope.Multiplier = ""
		input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{valid}
		edit(&input.Scope)
		repo := &profitRecalculationServiceRepository{}
		_, err := NewUsageService(repo, nil, nil, nil).PreviewProfitRecalculation(context.Background(), input)
		require.Equal(t, 400, infraerrors.Code(err))
		require.Empty(t, repo.inputs)
	}
}

func TestUsageServiceProfitRecalculationUpstreamBasisIsExplicitAndGrouped(t *testing.T) {
	input := validProfitRecalculationInput()
	input.Scope.Multiplier = ""
	input.Scope.RateBasis = "upstream"
	groupID := int64(31)
	input.Scope.GroupRates = []usagestats.ProfitRecalculationGroupRate{{UserID: 7, GroupID: &groupID, Multiplier: "2"}}
	repo := &profitRecalculationServiceRepository{}
	svc := NewUsageService(repo, nil, nil, nil)
	_, err := svc.PreviewProfitRecalculation(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, "upstream", repo.inputs[0].Scope.RateBasis)
	_, err = svc.ListProfitRecalculationGroups(context.Background(), input, 1, 20)
	require.Equal(t, 400, infraerrors.Code(err))
	for _, basis := range []string{"unknown", "UPSTREAM", "consumption"} {
		input.Scope.RateBasis = basis
		_, err = svc.PreviewProfitRecalculation(context.Background(), input)
		require.Equal(t, 400, infraerrors.Code(err))
	}
	input.Scope.RateBasis = "upstream"
	input.Scope.GroupRates = nil
	input.Scope.Multiplier = "2"
	_, err = svc.PreviewProfitRecalculation(context.Background(), input)
	require.Equal(t, 400, infraerrors.Code(err))
}
