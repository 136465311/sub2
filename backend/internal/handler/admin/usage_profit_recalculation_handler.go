package admin

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

// ListProfitRecalculationDetails exposes read-only, paged accounting detail.
// Multipliers are edited per returned record and submitted to preview later.
func (h *UsageHandler) ListProfitRecalculationDetails(c *gin.Context) {
	h.listProfitRecalculationRows(c, false)
}

func (h *UsageHandler) ListProfitRecalculationGroups(c *gin.Context) {
	h.listProfitRecalculationRows(c, true)
}

func (h *UsageHandler) listProfitRecalculationRows(c *gin.Context, grouped bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	queryInt := func(key string, fallback int64, maximum int64) (int64, bool) {
		values, provided := c.Request.URL.Query()[key]
		if !provided {
			return fallback, true
		}
		if len(values) != 1 {
			return 0, false
		}
		text := values[0]
		// Do not accept signs, decimals, or an empty explicitly supplied ID.
		text = strings.TrimSpace(text)
		if text == "" {
			return 0, false
		}
		for _, char := range text {
			if char < '0' || char > '9' {
				return 0, false
			}
		}
		value, err := strconv.ParseInt(text, 10, 64)
		return value, err == nil && value >= 0 && value <= maximum
	}
	userID, validUser := queryInt("user_id", 0, 9007199254740991)
	groupID, validGroup := queryInt("group_id", 0, 9007199254740991)
	page, validPage := queryInt("page", 1, 1000000)
	pageSize, validPageSize := queryInt("page_size", 20, 100)
	if !validUser || !validGroup || !validPage || !validPageSize || page < 1 || pageSize < 1 {
		response.BadRequest(c, "Invalid user_id, group_id, page or page_size")
		return
	}
	ongoing := false
	if values, provided := c.Request.URL.Query()["ongoing"]; provided {
		if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
			response.BadRequest(c, "ongoing must be true or false")
			return
		}
		ongoing = values[0] == "true"
	}
	for _, key := range []string{"start_at", "end_at", "start_date", "end_date", "timezone"} {
		if values, provided := c.Request.URL.Query()[key]; provided && len(values) != 1 {
			response.BadRequest(c, "Time filters must not be repeated")
			return
		}
	}
	_, snapshotProvided := c.Request.URL.Query()["snapshot_max_id"]
	_, groupRatesProvided := c.Request.URL.Query()["group_rates"]
	_, rateBasisProvided := c.Request.URL.Query()["rate_basis"]
	if c.Query("multiplier") != "" || c.Query("items") != "" || snapshotProvided || groupRatesProvided || rateBasisProvided {
		response.BadRequest(c, "Detail queries do not accept multipliers or write selections")
		return
	}
	input := usagestats.ProfitRecalculationInput{
		Scope: usagestats.ProfitRecalculationScope{
			StartDate: c.Query("start_date"), EndDate: c.Query("end_date"), Timezone: c.Query("timezone"),
			StartAt: c.Query("start_at"), EndAt: c.Query("end_at"), Ongoing: ongoing,
			UserID: userID, GroupID: groupID,
		},
		CreatedBy: subject.UserID,
	}
	var items any
	var err error
	if grouped {
		items, err = h.usageService.ListProfitRecalculationGroups(c.Request.Context(), input, int(page), int(pageSize))
	} else {
		items, err = h.usageService.ListProfitRecalculationDetails(c.Request.Context(), input, int(page), int(pageSize))
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}

// PreviewProfitRecalculation freezes an exact admin-scoped preview. It does not
// apply any cost change; the separate confirmation endpoint performs the write.
func (h *UsageHandler) PreviewProfitRecalculation(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	var scope usagestats.ProfitRecalculationScope
	var raw json.RawMessage
	if err := c.ShouldBindJSON(&raw); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	for field := range fields {
		if strings.EqualFold(field, "snapshot_max_id") {
			response.BadRequest(c, "Preview snapshots are server assigned")
			return
		}
	}
	if err := json.Unmarshal(raw, &scope); err != nil {
		response.BadRequest(c, "Invalid request body; multiplier must be a decimal string")
		return
	}
	preview, err := h.usageService.PreviewProfitRecalculation(c.Request.Context(), usagestats.ProfitRecalculationInput{Scope: scope, CreatedBy: subject.UserID})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, preview)
}

// ConfirmProfitRecalculation never trusts client-supplied cost totals or scope.
func (h *UsageHandler) ConfirmProfitRecalculation(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	var request struct {
		PreviewID string `json:"preview_id"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	preview, err := h.usageService.ConfirmProfitRecalculation(c.Request.Context(), request.PreviewID, subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, preview)
}
