package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type profitCorrectionRepository interface {
	SaveProfitCorrections(context.Context, usagestats.ProfitCorrectionSaveInput) (*usagestats.ProfitCorrectionSaveResult, error)
}

// SaveProfitCorrections confirms the values already visible in the list. There
// is intentionally no server-preview requirement and no per-request price write.
func (s *UsageService) SaveProfitCorrections(ctx context.Context, request usagestats.ProfitCorrectionSaveRequest, actor int64) (*usagestats.ProfitCorrectionSaveResult, error) {
	input, err := normalizeProfitRecalculationScope(usagestats.ProfitRecalculationInput{Scope: request.Scope, CreatedBy: actor})
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(strings.TrimSpace(request.RequestID))
	if err != nil || id == uuid.Nil || len(strings.TrimSpace(request.RequestID)) != 36 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_REQUEST_ID", "A valid idempotency request ID is required")
	}
	request.RequestID = id.String()
	scope := &input.Scope
	if scope.RateBasis != "upstream" || scope.SnapshotMaxID != 0 || scope.Items != nil || strings.TrimSpace(scope.Multiplier) != "" || len(scope.GroupRates) == 0 || len(scope.GroupRates) > 100 || len(request.ExpectedGroups) != len(scope.GroupRates) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Select 1 to 100 customer/group totals with account multipliers and their displayed snapshot")
	}
	scope.GroupRates = append([]usagestats.ProfitRecalculationGroupRate(nil), scope.GroupRates...)
	request.ExpectedGroups = append([]usagestats.ProfitCorrectionExpectedGroup(nil), request.ExpectedGroups...)
	key := func(user int64, group *int64) string {
		if group == nil {
			return fmt.Sprintf("%d:null", user)
		}
		return fmt.Sprintf("%d:%d", user, *group)
	}
	selected := make(map[string]bool, len(scope.GroupRates))
	for i := range scope.GroupRates {
		group := &scope.GroupRates[i]
		if group.UserID <= 0 || group.UserID > 9007199254740991 || (group.GroupID != nil && (*group.GroupID <= 0 || *group.GroupID > 9007199254740991)) || (scope.UserID > 0 && scope.UserID != group.UserID) || (scope.GroupID > 0 && (group.GroupID == nil || scope.GroupID != *group.GroupID)) || selected[key(group.UserID, group.GroupID)] {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Selected pairs must be unique and within the filter")
		}
		if group.GroupID != nil {
			copy := *group.GroupID
			group.GroupID = &copy
		}
		selected[key(group.UserID, group.GroupID)] = true
		group.Multiplier, err = normalizeProfitRecalculationMultiplier(group.Multiplier)
		if err != nil {
			return nil, err
		}
	}
	for i := range request.ExpectedGroups {
		expected := &request.ExpectedGroups[i]
		k := key(expected.UserID, expected.GroupID)
		if !selected[k] || expected.SnapshotMaxID <= 0 || expected.SnapshotMaxID > 9007199254740991 || expected.RequestCount <= 0 || expected.RequestCount > 9007199254740991 {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_CORRECTIONS", "Every selected pair requires exactly one valid displayed snapshot")
		}
		delete(selected, k)
		if expected.GroupID != nil {
			copy := *expected.GroupID
			expected.GroupID = &copy
		}
		for _, value := range []*string{&expected.Revenue, &expected.BaseCost, &expected.Cost} {
			text := strings.TrimSpace(*value)
			// API totals are plain exact decimal strings, never exponents, NaN or a client price.
			if len(text) == 0 || len(text) > 80 || strings.ContainsAny(text, "eE+-") {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_TOTAL", "Displayed totals must be nonnegative exact decimal strings")
			}
			amount, parseErr := decimal.NewFromString(text)
			if parseErr != nil || amount.IsNegative() || amount.Exponent() < -40 || amount.GreaterThan(decimal.New(1, 30)) {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_TOTAL", "Invalid displayed totals")
			}
			*value = amount.String()
		}
	}
	sort.Slice(scope.GroupRates, func(i, j int) bool {
		return key(scope.GroupRates[i].UserID, scope.GroupRates[i].GroupID) < key(scope.GroupRates[j].UserID, scope.GroupRates[j].GroupID)
	})
	sort.Slice(request.ExpectedGroups, func(i, j int) bool {
		return key(request.ExpectedGroups[i].UserID, request.ExpectedGroups[i].GroupID) < key(request.ExpectedGroups[j].UserID, request.ExpectedGroups[j].GroupID)
	})
	request.Scope = *scope
	repo, ok := s.usageRepo.(profitCorrectionRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit-analysis corrections")
	}
	return repo.SaveProfitCorrections(ctx, usagestats.ProfitCorrectionSaveInput{Request: request, ProfitRecalculationInput: input})
}
