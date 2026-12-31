package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type profitRecalculationRepository interface {
	PreviewProfitRecalculation(context.Context, usagestats.ProfitRecalculationInput) (*usagestats.ProfitRecalculationPreview, error)
	ConfirmProfitRecalculation(context.Context, string, int64) (*usagestats.ProfitRecalculationPreview, error)
}

var profitRecalculationMultiplierPattern = regexp.MustCompile(`^\d+(?:\.\d{1,6})?$`)

// PreviewProfitRecalculation validates the exact scope and requests a persisted,
// expiring preview. The repository must not update accounting costs here.
func (s *UsageService) PreviewProfitRecalculation(ctx context.Context, input usagestats.ProfitRecalculationInput) (*usagestats.ProfitRecalculationPreview, error) {
	if input.CreatedBy <= 0 {
		return nil, infraerrors.Unauthorized("UNAUTHORIZED", "Administrator identity required")
	}
	scope := &input.Scope
	if scope.UserID < 0 || scope.GroupID < 0 || (scope.UserID == 0 && scope.GroupID == 0) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "Select a user or group; unrestricted recalculation is not allowed")
	}
	scope.StartDate = strings.TrimSpace(scope.StartDate)
	scope.EndDate = strings.TrimSpace(scope.EndDate)
	scope.Timezone = strings.TrimSpace(scope.Timezone)
	if scope.Timezone == "" {
		scope.Timezone = timezone.Location().String()
	}
	location, err := time.LoadLocation(scope.Timezone)
	if err != nil {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_TIMEZONE", "Invalid timezone")
	}
	// UTC date arithmetic counts calendar days, unaffected by DST transitions.
	firstDay, startErr := time.Parse("2006-01-02", scope.StartDate)
	lastDay, endErr := time.Parse("2006-01-02", scope.EndDate)
	if startErr != nil || endErr != nil || firstDay.Year() < 1 || lastDay.Year() < 1 ||
		firstDay.Format("2006-01-02") != scope.StartDate || lastDay.Format("2006-01-02") != scope.EndDate || lastDay.Before(firstDay) ||
		lastDay.Sub(firstDay) >= 366*24*time.Hour {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_DATE_RANGE", "Use an inclusive YYYY-MM-DD range of at most 366 calendar days")
	}
	input.StartTime = time.Date(firstDay.Year(), firstDay.Month(), firstDay.Day(), 0, 0, 0, 0, location)
	input.EndTime = time.Date(lastDay.Year(), lastDay.Month(), lastDay.Day()+1, 0, 0, 0, 0, location)
	// Some timezone changes skip a calendar date entirely; never silently widen a scope.
	if input.StartTime.Format("2006-01-02") != scope.StartDate ||
		input.EndTime.AddDate(0, 0, -1).Format("2006-01-02") != scope.EndDate || !input.EndTime.After(input.StartTime) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_DATE_RANGE", "The selected calendar dates are not valid in this timezone")
	}
	scope.Multiplier = strings.TrimSpace(scope.Multiplier)
	if len(scope.Multiplier) > 20 || !profitRecalculationMultiplierPattern.MatchString(scope.Multiplier) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_MULTIPLIER", "Use a nonnegative multiplier up to 1000000 with at most 6 decimal places")
	}
	multiplier, err := decimal.NewFromString(scope.Multiplier)
	if err != nil || multiplier.IsNegative() || multiplier.GreaterThan(decimal.NewFromInt(1000000)) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_MULTIPLIER", "Use a nonnegative multiplier up to 1000000 with at most 6 decimal places")
	}
	scope.Multiplier = multiplier.StringFixed(6)
	repo, ok := s.usageRepo.(profitRecalculationRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit recalculation")
	}
	return repo.PreviewProfitRecalculation(ctx, input)
}

// ConfirmProfitRecalculation accepts only a server-issued preview ID. Amounts,
// scope, and identity are loaded and revalidated by the repository, not the caller.
func (s *UsageService) ConfirmProfitRecalculation(ctx context.Context, previewID string, actor int64) (*usagestats.ProfitRecalculationPreview, error) {
	if actor <= 0 {
		return nil, infraerrors.Unauthorized("UNAUTHORIZED", "Administrator identity required")
	}
	previewID = strings.TrimSpace(previewID)
	id, err := uuid.Parse(previewID)
	if err != nil || len(previewID) != 36 || id == uuid.Nil {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_PREVIEW_ID", "A valid preview ID is required; create a new preview first")
	}
	repo, ok := s.usageRepo.(profitRecalculationRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit recalculation")
	}
	return repo.ConfirmProfitRecalculation(ctx, id.String(), actor)
}
