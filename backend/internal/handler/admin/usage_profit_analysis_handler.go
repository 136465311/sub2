package admin

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/gin-gonic/gin"
)

// ProfitAnalysis returns an admin-only profit report aggregated from usage logs.
func (h *UsageHandler) ProfitAnalysis(c *gin.Context) {
	userTZ := strings.TrimSpace(c.Query("timezone"))
	if userTZ == "" {
		userTZ = timezone.Location().String()
	}
	if _, err := time.LoadLocation(userTZ); err != nil {
		response.BadRequest(c, "Invalid timezone")
		return
	}
	now := timezone.NowInUserLocation(userTZ)
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	var startTime, endTime time.Time
	if startDate != "" || endDate != "" {
		if startDate == "" || endDate == "" {
			response.BadRequest(c, "Both start_date and end_date are required")
			return
		}
		var err error
		startTime, err = timezone.ParseInUserLocation("2006-01-02", startDate, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid start_date format, use YYYY-MM-DD")
			return
		}
		endTime, err = timezone.ParseInUserLocation("2006-01-02", endDate, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid end_date format, use YYYY-MM-DD")
			return
		}
		endTime = endTime.AddDate(0, 0, 1)
	} else {
		startTime = timezone.StartOfDayInUserLocation(now.AddDate(0, 0, -29), userTZ)
		endTime = now
	}
	if !endTime.After(startTime) {
		response.BadRequest(c, "end_date must be on or after start_date")
		return
	}

	userID, ok := parseProfitAnalysisID(c, "user_id")
	if !ok {
		return
	}
	accountID, ok := parseProfitAnalysisID(c, "account_id")
	if !ok {
		return
	}
	groupID, ok := parseProfitAnalysisID(c, "group_id")
	if !ok {
		return
	}

	var billingType *int8
	if raw := strings.TrimSpace(c.Query("billing_type")); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 8)
		if err != nil {
			response.BadRequest(c, "Invalid billing_type")
			return
		}
		parsed := int8(value)
		billingType = &parsed
	}

	var imageGroupID int64
	var imageCostPerImage *float64
	imageGroupRaw := strings.TrimSpace(c.Query("image_group_id"))
	imageCostRaw := strings.TrimSpace(c.Query("image_cost_per_image"))
	if imageGroupRaw != "" || imageCostRaw != "" {
		if imageGroupRaw == "" || imageCostRaw == "" {
			response.BadRequest(c, "image_group_id and image_cost_per_image must be provided together")
			return
		}
		parsedGroupID, err := strconv.ParseInt(imageGroupRaw, 10, 64)
		if err != nil || parsedGroupID <= 0 {
			response.BadRequest(c, "Invalid image_group_id")
			return
		}
		parsedCost, err := strconv.ParseFloat(imageCostRaw, 64)
		if err != nil || math.IsNaN(parsedCost) || math.IsInf(parsedCost, 0) || parsedCost <= 0 {
			response.BadRequest(c, "image_cost_per_image must be a finite value greater than zero")
			return
		}
		imageGroupID = parsedGroupID
		imageCostPerImage = &parsedCost
	}

	report, err := h.usageService.GetProfitAnalysis(c.Request.Context(), usagestats.ProfitAnalysisFilters{
		StartTime: startTime, EndTime: endTime, Timezone: userTZ,
		UserID: userID, AccountID: accountID, GroupID: groupID,
		Model: strings.TrimSpace(c.Query("model")), BillingType: billingType,
		ImageGroupID: imageGroupID, ImageCostPerImage: imageCostPerImage,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, report)
}

func parseProfitAnalysisID(c *gin.Context, name string) (int64, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return 0, true
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		response.BadRequest(c, "Invalid "+name)
		return 0, false
	}
	return value, true
}
