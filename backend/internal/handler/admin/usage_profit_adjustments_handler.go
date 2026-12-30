package admin

import (
	"encoding/json"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

// CreateProfitAdjustment records an admin-only dated manual profit change.
func (h *UsageHandler) CreateProfitAdjustment(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	var request struct {
		Date   string          `json:"date"`
		Amount json.RawMessage `json:"amount"`
		Note   string          `json:"note"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	amount := strings.TrimSpace(string(request.Amount))
	if amount == "" || amount[0] == '"' {
		response.BadRequest(c, "amount must be a number")
		return
	}
	entry, err := h.usageService.CreateProfitAdjustment(c.Request.Context(), usagestats.CreateProfitAdjustmentInput{
		Date: request.Date, Amount: amount, Note: request.Note, CreatedBy: subject.UserID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, entry)
}
