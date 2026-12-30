package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

type profitAdjustmentServiceRepository struct {
	UsageLogRepository
	inputs []usagestats.CreateProfitAdjustmentInput
	err    error
}

func (r *profitAdjustmentServiceRepository) CreateProfitAdjustment(_ context.Context, input usagestats.CreateProfitAdjustmentInput) (*usagestats.ProfitAdjustment, error) {
	r.inputs = append(r.inputs, input)
	if r.err != nil {
		return nil, r.err
	}
	return &usagestats.ProfitAdjustment{ID: 1, Date: input.Date, Note: input.Note}, nil
}

func TestUsageServiceCreateProfitAdjustmentValidatesAndNormalizes(t *testing.T) {
	for _, amount := range []string{"25.5", "-5.25", "0.000001", "1e-6", "1000000000", "-1000000000", "1.0000000"} {
		t.Run(amount, func(t *testing.T) {
			repo := &profitAdjustmentServiceRepository{}
			svc := NewUsageService(repo, nil, nil, nil)
			got, err := svc.CreateProfitAdjustment(context.Background(), usagestats.CreateProfitAdjustmentInput{Date: "2026-12-01", Amount: amount, Note: "  手动调整  ", CreatedBy: 7})
			require.NoError(t, err)
			require.Equal(t, int64(1), got.ID)
			require.Len(t, repo.inputs, 1)
			require.Equal(t, "手动调整", repo.inputs[0].Note)
			require.Contains(t, repo.inputs[0].Amount, ".")
			require.Equal(t, int64(7), repo.inputs[0].CreatedBy)
		})
	}
}

func TestUsageServiceCreateProfitAdjustmentRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, date, amount, note string
		actor                    int64
	}{
		{name: "invalid_date", date: "2026-02-30", amount: "1", actor: 7},
		{name: "noncanonical_date", date: "2026-2-01", amount: "1", actor: 7},
		{name: "year_zero", date: "0000-01-01", amount: "1", actor: 7},
		{name: "zero", date: "2026-12-01", amount: "0", actor: 7},
		{name: "nan", date: "2026-12-01", amount: "NaN", actor: 7},
		{name: "infinite", date: "2026-12-01", amount: "Infinity", actor: 7},
		{name: "overflow", date: "2026-12-01", amount: "1000000000.000001", actor: 7},
		{name: "negative_overflow", date: "2026-12-01", amount: "-1000000000.000001", actor: 7},
		{name: "precision", date: "2026-12-01", amount: "0.0000001", actor: 7},
		{name: "exponent_overflow", date: "2026-12-01", amount: "1e999999999", actor: 7},
		{name: "exponent_underflow", date: "2026-12-01", amount: "1e-999999999", actor: 7},
		{name: "long_amount", date: "2026-12-01", amount: strings.Repeat("9", 65), actor: 7},
		{name: "long_note", date: "2026-12-01", amount: "1", note: strings.Repeat("字", 501), actor: 7},
		{name: "missing_actor", date: "2026-12-01", amount: "1", actor: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &profitAdjustmentServiceRepository{}
			svc := NewUsageService(repo, nil, nil, nil)
			got, err := svc.CreateProfitAdjustment(context.Background(), usagestats.CreateProfitAdjustmentInput{Date: tc.date, Amount: tc.amount, Note: tc.note, CreatedBy: tc.actor})
			require.Error(t, err)
			require.Nil(t, got)
			require.Empty(t, repo.inputs)
		})
	}
}

func TestUsageServiceCreateProfitAdjustmentPropagatesRepositoryFailure(t *testing.T) {
	failure := errors.New("database unavailable")
	repo := &profitAdjustmentServiceRepository{err: failure}
	svc := NewUsageService(repo, nil, nil, nil)
	_, err := svc.CreateProfitAdjustment(context.Background(), usagestats.CreateProfitAdjustmentInput{Date: "2026-12-01", Amount: "1", CreatedBy: 7})
	require.ErrorIs(t, err, failure)
}
