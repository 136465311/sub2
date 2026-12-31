package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

// PreviewProfitRecalculation freezes an exact admin-scoped preview. It does not
// apply any cost change; the separate confirmation endpoint performs the write.
func (h *UsageHandler) PreviewProfitRecalculation(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	var scope usagestats.ProfitRecalculationScope
	if err := c.ShouldBindJSON(&scope); err != nil {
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
