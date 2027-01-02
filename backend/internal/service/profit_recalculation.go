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

type profitRecalculationDetailsRepository interface {
	ListProfitRecalculationDetails(context.Context, usagestats.ProfitRecalculationInput, int, int) (*usagestats.ProfitRecalculationDetails, error)
}

type profitRecalculationGroupsRepository interface {
	ListProfitRecalculationGroups(context.Context, usagestats.ProfitRecalculationInput, int, int) (*usagestats.ProfitRecalculationGroups, error)
}

var profitRecalculationMultiplierPattern = regexp.MustCompile(`^\d+(?:\.\d{1,6})?$`)
var profitCorrectionInstantPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$`)

// PreviewProfitRecalculation validates the exact scope and requests a persisted,
// expiring preview. The repository must not update accounting costs here.
func (s *UsageService) PreviewProfitRecalculation(ctx context.Context, input usagestats.ProfitRecalculationInput) (*usagestats.ProfitRecalculationPreview, error) {
	input, err := normalizeProfitRecalculationScope(input)
	if err != nil {
		return nil, err
	}
	scope := &input.Scope
	if scope.StartAt != "" {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "Effective-time multiplier rules must use direct confirmation, not legacy previews")
	}
	if scope.RateBasis != "" && (scope.RateBasis != "upstream" || scope.GroupRates == nil) {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_RATE_BASIS", "Upstream multipliers require explicit grouped selections")
	}
	if scope.SnapshotMaxID != 0 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SNAPSHOT", "Preview snapshot bounds are server assigned")
	}
	// An explicit list denotes individual usage records, not a scope-wide rule.
	// Do not silently fall back to a global multiplier for an empty selection.
	if scope.GroupRates != nil {
		if len(scope.GroupRates) == 0 || len(scope.GroupRates) > 100 || scope.Items != nil || strings.TrimSpace(scope.Multiplier) != "" {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_GROUPS", "Select 1 to 100 user/group totals without another multiplier mode")
		}
		scope.GroupRates = append([]usagestats.ProfitRecalculationGroupRate(nil), scope.GroupRates...)
		seen := make(map[string]bool, len(scope.GroupRates))
		for i := range scope.GroupRates {
			group := &scope.GroupRates[i]
			if group.UserID <= 0 || group.UserID > 9007199254740991 || (group.GroupID != nil && (*group.GroupID <= 0 || *group.GroupID > 9007199254740991)) || (scope.UserID > 0 && scope.UserID != group.UserID) || (scope.GroupID > 0 && (group.GroupID == nil || scope.GroupID != *group.GroupID)) {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_GROUPS", "Selected user/group pairs must be valid and within the filter")
			}
			key := fmt.Sprintf("%d:null", group.UserID)
			if group.GroupID != nil {
				value := *group.GroupID
				group.GroupID = &value
				key = fmt.Sprintf("%d:%d", group.UserID, value)
			}
			if seen[key] {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_GROUPS", "Selected user/group pairs must not repeat")
			}
			seen[key] = true
			group.Multiplier, err = normalizeProfitRecalculationMultiplier(group.Multiplier)
			if err != nil {
				return nil, err
			}
		}
	} else if scope.Items != nil {
		if len(scope.Items) == 0 || len(scope.Items) > 1000 || strings.TrimSpace(scope.Multiplier) != "" {
			return nil, infraerrors.BadRequest("INVALID_PROFIT_ITEMS", "Select 1 to 1000 usage records with individual multipliers; do not also supply a scope multiplier")
		}
		scope.Items = append([]usagestats.ProfitRecalculationRate(nil), scope.Items...)
		seen := make(map[int64]struct{}, len(scope.Items))
		for i := range scope.Items {
			item := &scope.Items[i]
			if item.UsageLogID <= 0 || item.UsageLogID > 9007199254740991 {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_ITEMS", "Usage record IDs must be positive safe integers")
			}
			if _, exists := seen[item.UsageLogID]; exists {
				return nil, infraerrors.BadRequest("INVALID_PROFIT_ITEMS", "Usage record IDs must not repeat")
			}
			seen[item.UsageLogID] = struct{}{}
			item.Multiplier, err = normalizeProfitRecalculationMultiplier(item.Multiplier)
			if err != nil {
				return nil, err
			}
		}
		scope.Multiplier = ""
	} else {
		// Compatibility for already-issued scope-multiplier clients. The new
		// details editor sends only items and never uses this path.
		scope.Multiplier, err = normalizeProfitRecalculationMultiplier(scope.Multiplier)
		if err != nil {
			return nil, err
		}
	}
	repo, ok := s.usageRepo.(profitRecalculationRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit recalculation")
	}
	return repo.PreviewProfitRecalculation(ctx, input)
}

// ListProfitRecalculationDetails reads paged usage records without creating a
// preview or modifying cost accounting. Dates and entity intersection are the
// same as for the separately confirmed write operation.
func (s *UsageService) ListProfitRecalculationDetails(ctx context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationDetails, error) {
	if page < 1 || page > 1000000 || pageSize < 1 || pageSize > 100 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_PAGINATION", "Use page 1 to 1000000 and page_size 1 to 100")
	}
	input, err := normalizeProfitRecalculationScope(input)
	if err != nil {
		return nil, err
	}
	if input.Scope.Items != nil || input.Scope.GroupRates != nil || input.Scope.SnapshotMaxID != 0 || input.Scope.RateBasis != "" || strings.TrimSpace(input.Scope.Multiplier) != "" {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "Detail queries do not accept cost multipliers or selected write items")
	}
	repo, ok := s.usageRepo.(profitRecalculationDetailsRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support profit detail queries")
	}
	return repo.ListProfitRecalculationDetails(ctx, input, page, pageSize)
}

func (s *UsageService) ListProfitRecalculationGroups(ctx context.Context, input usagestats.ProfitRecalculationInput, page, pageSize int) (*usagestats.ProfitRecalculationGroups, error) {
	if page < 1 || page > 1000000 || pageSize < 1 || pageSize > 100 {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_PAGINATION", "Use page 1 to 1000000 and page_size 1 to 100")
	}
	input, err := normalizeProfitRecalculationScope(input)
	if err != nil {
		return nil, err
	}
	if input.Scope.Items != nil || input.Scope.GroupRates != nil || input.Scope.SnapshotMaxID != 0 || input.Scope.RateBasis != "" || strings.TrimSpace(input.Scope.Multiplier) != "" {
		return nil, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "Group queries do not accept multipliers, snapshots or write selections")
	}
	repo, ok := s.usageRepo.(profitRecalculationGroupsRepository)
	if !ok {
		return nil, fmt.Errorf("usage repository does not support grouped profit queries")
	}
	return repo.ListProfitRecalculationGroups(ctx, input, page, pageSize)
}

func normalizeProfitRecalculationScope(input usagestats.ProfitRecalculationInput) (usagestats.ProfitRecalculationInput, error) {
	if input.CreatedBy <= 0 {
		return input, infraerrors.Unauthorized("UNAUTHORIZED", "Administrator identity required")
	}
	scope := &input.Scope
	if scope.UserID < 0 || scope.UserID > 9007199254740991 || scope.GroupID < 0 || scope.GroupID > 9007199254740991 || (scope.UserID == 0 && scope.GroupID == 0) {
		return input, infraerrors.BadRequest("INVALID_PROFIT_SCOPE", "Select a user or group; unrestricted recalculation is not allowed")
	}
	scope.StartDate = strings.TrimSpace(scope.StartDate)
	scope.EndDate = strings.TrimSpace(scope.EndDate)
	scope.StartAt = strings.TrimSpace(scope.StartAt)
	scope.EndAt = strings.TrimSpace(scope.EndAt)
	scope.Timezone = strings.TrimSpace(scope.Timezone)
	if scope.Timezone == "" {
		scope.Timezone = timezone.Location().String()
	}
	location, err := time.LoadLocation(scope.Timezone)
	if err != nil {
		return input, infraerrors.BadRequest("INVALID_PROFIT_TIMEZONE", "Invalid timezone")
	}
	if scope.StartAt != "" || scope.EndAt != "" || scope.Ongoing {
		if scope.StartAt == "" || scope.StartDate != "" || scope.EndDate != "" || (scope.Ongoing && scope.EndAt != "") || (!scope.Ongoing && scope.EndAt == "") {
			return input, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "Use a precise start instant and either ongoing mode or a precise ending instant, without calendar-date filters")
		}
		parseInstant := func(raw string) (time.Time, error) {
			if !profitCorrectionInstantPattern.MatchString(raw) {
				return time.Time{}, fmt.Errorf("RFC3339 whole-second instant required")
			}
			instant, parseErr := time.Parse(time.RFC3339, raw)
			if parseErr != nil || instant.UTC().Year() < 1 || instant.UTC().Year() > 9999 {
				return time.Time{}, fmt.Errorf("invalid RFC3339 instant")
			}
			return instant.UTC(), nil
		}
		input.StartTime, err = parseInstant(scope.StartAt)
		if err != nil {
			return input, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "Start time must be a valid RFC3339 instant with timezone and whole-second precision")
		}
		scope.StartAt = input.StartTime.Format(time.RFC3339)
		if scope.Ongoing {
			// This is only the read boundary for the current list. A confirmed
			// ongoing rule is persisted with a NULL end and includes future usage.
			input.EndTime = time.Now().UTC()
		} else {
			input.EndTime, err = parseInstant(scope.EndAt)
			if err != nil || !input.StartTime.Before(input.EndTime) {
				return input, infraerrors.BadRequest("INVALID_PROFIT_EFFECTIVE_TIME", "End time must be a later RFC3339 whole-second instant; the ending instant is exclusive")
			}
			scope.EndAt = input.EndTime.Format(time.RFC3339)
		}
		return input, nil
	}
	// UTC date arithmetic counts calendar days, unaffected by DST transitions.
	firstDay, startErr := time.Parse("2006-01-02", scope.StartDate)
	lastDay, endErr := time.Parse("2006-01-02", scope.EndDate)
	if startErr != nil || endErr != nil || firstDay.Year() < 1 || lastDay.Year() < 1 ||
		firstDay.Format("2006-01-02") != scope.StartDate || lastDay.Format("2006-01-02") != scope.EndDate || lastDay.Before(firstDay) ||
		lastDay.Sub(firstDay) >= 366*24*time.Hour {
		return input, infraerrors.BadRequest("INVALID_PROFIT_DATE_RANGE", "Use an inclusive YYYY-MM-DD range of at most 366 calendar days")
	}
	input.StartTime = time.Date(firstDay.Year(), firstDay.Month(), firstDay.Day(), 0, 0, 0, 0, location)
	input.EndTime = time.Date(lastDay.Year(), lastDay.Month(), lastDay.Day()+1, 0, 0, 0, 0, location)
	// Some timezone changes skip a calendar date entirely; never silently widen a scope.
	if input.StartTime.Format("2006-01-02") != scope.StartDate ||
		input.EndTime.AddDate(0, 0, -1).Format("2006-01-02") != scope.EndDate || !input.EndTime.After(input.StartTime) {
		return input, infraerrors.BadRequest("INVALID_PROFIT_DATE_RANGE", "The selected calendar dates are not valid in this timezone")
	}
	return input, nil
}

func normalizeProfitRecalculationMultiplier(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) > 20 || !profitRecalculationMultiplierPattern.MatchString(value) {
		return "", infraerrors.BadRequest("INVALID_PROFIT_MULTIPLIER", "Use a nonnegative multiplier up to 1000000 with at most 6 decimal places")
	}
	multiplier, err := decimal.NewFromString(value)
	if err != nil || multiplier.IsNegative() || multiplier.GreaterThan(decimal.NewFromInt(1000000)) {
		return "", infraerrors.BadRequest("INVALID_PROFIT_MULTIPLIER", "Use a nonnegative multiplier up to 1000000 with at most 6 decimal places")
	}
	return multiplier.StringFixed(6), nil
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
