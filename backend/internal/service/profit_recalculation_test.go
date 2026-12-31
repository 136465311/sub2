package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

const testProfitPreviewID = "9d1b330e-198a-48cc-9d0d-3d0d8c7fb6c6"

type profitRecalculationServiceRepository struct {
	UsageLogRepository
	inputs         []usagestats.ProfitRecalculationInput
	confirmedID    string
	confirmedActor int64
	err            error
}

func (r *profitRecalculationServiceRepository) PreviewProfitRecalculation(_ context.Context, input usagestats.ProfitRecalculationInput) (*usagestats.ProfitRecalculationPreview, error) {
	r.inputs = append(r.inputs, input)
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitRecalculationPreview{ID: testProfitPreviewID, Scope: input.Scope, MatchedRecords: 2, Revenue: 1000, NewCost: 600, NewProfit: 400}, nil
}

func (r *profitRecalculationServiceRepository) ConfirmProfitRecalculation(_ context.Context, id string, actor int64) (*usagestats.ProfitRecalculationPreview, error) {
	r.confirmedID, r.confirmedActor = id, actor
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitRecalculationPreview{ID: id, Confirmed: true}, nil
}

func validProfitRecalculationInput() usagestats.ProfitRecalculationInput {
	return usagestats.ProfitRecalculationInput{
		Scope:     usagestats.ProfitRecalculationScope{StartDate: "2026-12-01", EndDate: "2026-12-10", Timezone: "Asia/Shanghai", UserID: 7, GroupID: 31, Multiplier: "0.6"},
		CreatedBy: 9,
	}
}

func TestUsageServicePreviewProfitRecalculationNormalizesScopedInput(t *testing.T) {
	repo := &profitRecalculationServiceRepository{}
	svc := NewUsageService(repo, nil, nil, nil)
	input := validProfitRecalculationInput()
	// Caller-provided timestamp fields must not override the canonical date scope.
	input.StartTime, input.EndTime = time.Time{}, time.Time{}
	got, err := svc.PreviewProfitRecalculation(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, int64(2), got.MatchedRecords)
	require.Len(t, repo.inputs, 1)
	written := repo.inputs[0]
	require.Equal(t, "0.600000", written.Scope.Multiplier)
	require.Equal(t, int64(9), written.CreatedBy)
	require.Equal(t, int64(7), written.Scope.UserID)
	require.Equal(t, int64(31), written.Scope.GroupID)
	require.Equal(t, "2026-11-30T16:00:00Z", written.StartTime.UTC().Format(time.RFC3339))
	require.Equal(t, "2026-12-10T16:00:00Z", written.EndTime.UTC().Format(time.RFC3339))
}

func TestUsageServicePreviewProfitRecalculationAcceptsOneEntityAndZeroRate(t *testing.T) {
	for _, scope := range []struct{ user, group int64 }{{7, 0}, {0, 31}, {7, 31}} {
		repo := &profitRecalculationServiceRepository{}
		input := validProfitRecalculationInput()
		input.Scope.UserID, input.Scope.GroupID, input.Scope.Multiplier = scope.user, scope.group, "0"
		_, err := NewUsageService(repo, nil, nil, nil).PreviewProfitRecalculation(context.Background(), input)
		require.NoError(t, err)
		require.Equal(t, "0.000000", repo.inputs[0].Scope.Multiplier)
	}
}

func TestUsageServicePreviewProfitRecalculationUsesCalendarDaysAcrossDST(t *testing.T) {
	for _, tc := range []struct {
		date  string
		hours time.Duration
	}{{"2026-03-08", 23}, {"2026-11-01", 25}} {
		repo := &profitRecalculationServiceRepository{}
		input := validProfitRecalculationInput()
		input.Scope.StartDate, input.Scope.EndDate, input.Scope.Timezone = tc.date, tc.date, "America/New_York"
		_, err := NewUsageService(repo, nil, nil, nil).PreviewProfitRecalculation(context.Background(), input)
		require.NoError(t, err)
		require.Equal(t, tc.hours*time.Hour, repo.inputs[0].EndTime.Sub(repo.inputs[0].StartTime))
	}
}

func TestUsageServicePreviewProfitRecalculationRejectsUnsafeInput(t *testing.T) {
	tests := map[string]func(*usagestats.ProfitRecalculationInput){
		"unrestricted":      func(i *usagestats.ProfitRecalculationInput) { i.Scope.UserID, i.Scope.GroupID = 0, 0 },
		"negative_user":     func(i *usagestats.ProfitRecalculationInput) { i.Scope.UserID = -1 },
		"negative_group":    func(i *usagestats.ProfitRecalculationInput) { i.Scope.GroupID = -1 },
		"actor":             func(i *usagestats.ProfitRecalculationInput) { i.CreatedBy = 0 },
		"invalid_date":      func(i *usagestats.ProfitRecalculationInput) { i.Scope.StartDate = "2026-02-30" },
		"year_zero":         func(i *usagestats.ProfitRecalculationInput) { i.Scope.StartDate = "0000-01-01" },
		"noncanonical_date": func(i *usagestats.ProfitRecalculationInput) { i.Scope.StartDate = "2026-2-01" },
		"inverted":          func(i *usagestats.ProfitRecalculationInput) { i.Scope.StartDate = "2026-12-11" },
		"too_long": func(i *usagestats.ProfitRecalculationInput) {
			i.Scope.StartDate, i.Scope.EndDate = "2025-01-01", "2026-01-02"
		},
		"timezone": func(i *usagestats.ProfitRecalculationInput) { i.Scope.Timezone = "INVALID/ZONE" },
		"skipped_day": func(i *usagestats.ProfitRecalculationInput) {
			i.Scope.StartDate, i.Scope.EndDate, i.Scope.Timezone = "2011-12-30", "2011-12-30", "Pacific/Apia"
		},
	}
	for _, value := range []string{"", "-0.1", "NaN", "Infinity", "1e-6", "0.0000001", "1000000.000001", ".6", "1.", strings.Repeat("9", 65)} {
		value := value
		tests["rate_"+value] = func(i *usagestats.ProfitRecalculationInput) { i.Scope.Multiplier = value }
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			repo := &profitRecalculationServiceRepository{}
			input := validProfitRecalculationInput()
			mutate(&input)
			got, err := NewUsageService(repo, nil, nil, nil).PreviewProfitRecalculation(context.Background(), input)
			require.Error(t, err)
			require.Nil(t, got)
			require.Empty(t, repo.inputs)
		})
	}
}

func TestUsageServiceConfirmProfitRecalculationUsesOnlyServerPreview(t *testing.T) {
	repo := &profitRecalculationServiceRepository{}
	got, err := NewUsageService(repo, nil, nil, nil).ConfirmProfitRecalculation(context.Background(), " "+testProfitPreviewID+" ", 9)
	require.NoError(t, err)
	require.True(t, got.Confirmed)
	require.Equal(t, testProfitPreviewID, repo.confirmedID)
	require.Equal(t, int64(9), repo.confirmedActor)
}

func TestUsageServiceConfirmProfitRecalculationRejectsInvalidIDAndActor(t *testing.T) {
	for _, tc := range []struct {
		id    string
		actor int64
	}{{"", 9}, {"not-a-preview", 9}, {"00000000-0000-0000-0000-000000000000", 9}, {testProfitPreviewID, 0}} {
		repo := &profitRecalculationServiceRepository{}
		_, err := NewUsageService(repo, nil, nil, nil).ConfirmProfitRecalculation(context.Background(), tc.id, tc.actor)
		require.Error(t, err)
		require.Empty(t, repo.confirmedID)
	}
}

func TestUsageServiceProfitRecalculationPropagatesRepositoryErrors(t *testing.T) {
	for _, failure := range []error{errors.New("storage unavailable"), infraerrors.Conflict("PROFIT_PREVIEW_STALE", "Create a new preview")} {
		repo := &profitRecalculationServiceRepository{err: failure}
		svc := NewUsageService(repo, nil, nil, nil)
		_, err := svc.PreviewProfitRecalculation(context.Background(), validProfitRecalculationInput())
		require.ErrorIs(t, err, failure)
		_, err = svc.ConfirmProfitRecalculation(context.Background(), testProfitPreviewID, 9)
		require.ErrorIs(t, err, failure)
	}
}
