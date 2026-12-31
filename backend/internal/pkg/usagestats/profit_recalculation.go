package usagestats

import "time"

// ProfitRecalculationScope is an intersection: a date interval and at least one
// specific usage owner or group. Multiplier is applied to actual consumption.
type ProfitRecalculationScope struct {
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	Timezone   string `json:"timezone"`
	UserID     int64  `json:"user_id"`
	GroupID    int64  `json:"group_id"`
	Multiplier string `json:"multiplier"`
}

type ProfitRecalculationInput struct {
	Scope     ProfitRecalculationScope
	StartTime time.Time
	EndTime   time.Time
	CreatedBy int64
}

type ProfitRecalculationPreview struct {
	ID                 string                   `json:"id"`
	Scope              ProfitRecalculationScope `json:"scope"`
	MatchedRecords     int64                    `json:"matched_records"`
	Revenue            float64                  `json:"revenue"`
	OldCost            float64                  `json:"old_cost"`
	OldProfit          float64                  `json:"old_profit"`
	NewCost            float64                  `json:"new_cost"`
	NewProfit          float64                  `json:"new_profit"`
	CostDelta          float64                  `json:"cost_delta"`
	ProfitDelta        float64                  `json:"profit_delta"`
	UnknownCostRecords int64                    `json:"unknown_cost_records"`
	ExpiresAt          time.Time                `json:"expires_at"`
	Confirmed          bool                     `json:"confirmed"`
	ConfirmedAt        *time.Time               `json:"confirmed_at,omitempty"`
}
