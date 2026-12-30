package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/shopspring/decimal"
)

type profitAnalysisRepository interface {
	GetProfitAnalysis(ctx context.Context, filters usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error)
}

type profitAdjustmentRepository interface {
	CreateProfitAdjustment(context.Context, usagestats.CreateProfitAdjustmentInput) (*usagestats.ProfitAdjustment, error)
}

// CreateProfitAdjustment records a dated accounting change without modifying usage or balances.
func (s *UsageService) CreateProfitAdjustment(ctx context.Context, input usagestats.CreateProfitAdjustmentInput) (*usagestats.ProfitAdjustment, error) {
	date, err := time.Parse("2006-01-02", input.Date)
	if err != nil || date.Year() < 1 || date.Format("2006-01-02") != input.Date {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_ADJUSTMENT_DATE", "Invalid date, use YYYY-MM-DD")
	}
	if len(input.Amount) > 64 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_ADJUSTMENT_AMOUNT", "amount must be nonzero, within +/-1000000000, with at most 6 decimal places")
	}
	amount, err := decimal.NewFromString(input.Amount)
	if err != nil || amount.Exponent() < -64 || amount.Exponent() > 9 || amount.IsZero() || amount.Abs().GreaterThan(decimal.NewFromInt(1000000000)) || !amount.Equal(amount.Round(6)) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_ADJUSTMENT_AMOUNT", "amount must be nonzero, within +/-1000000000, with at most 6 decimal places")
	}
	input.Note = strings.TrimSpace(input.Note)
	if !utf8.ValidString(input.Note) || utf8.RuneCountInString(input.Note) > 500 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_ADJUSTMENT_NOTE", "note must not exceed 500 characters")
	}
	if input.CreatedBy <= 0 {
		return nil, infraerrors.Unauthorized("UNAUTHORIZED", "Administrator identity required")
	}
	input.Amount = amount.StringFixed(6)
	repo, ok := s.usageRepo.(profitAdjustmentRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit adjustments")
	}
	return repo.CreateProfitAdjustment(ctx, input)
}

// GetProfitAnalysis returns a read-only profit summary from usage logs.
func (s *UsageService) GetProfitAnalysis(ctx context.Context, filters usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error) {
	repo, ok := s.usageRepo.(profitAnalysisRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit analysis")
	}
	return repo.GetProfitAnalysis(ctx, filters)
}
