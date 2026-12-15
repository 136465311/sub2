package service

import (
	"context"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

type profitAnalysisRepository interface {
	GetProfitAnalysis(ctx context.Context, filters usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error)
}

// GetProfitAnalysis returns a read-only profit summary from usage logs.
func (s *UsageService) GetProfitAnalysis(ctx context.Context, filters usagestats.ProfitAnalysisFilters) (*usagestats.ProfitAnalysisResponse, error) {
	repo, ok := s.usageRepo.(profitAnalysisRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit analysis")
	}
	return repo.GetProfitAnalysis(ctx, filters)
}
