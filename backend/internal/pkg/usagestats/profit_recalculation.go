package usagestats

import "time"

// ProfitRecalculationScope is an intersection: a date interval and at least one
// specific usage owner or group. Multiplier is applied to actual consumption.
type ProfitRecalculationScope struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	// StartAt/EndAt are explicit RFC3339 whole-second instants. Ongoing has no
	// ending instant; list queries stop at now but saved rules keep applying.
	StartAt    string                         `json:"start_at,omitempty"`
	EndAt      string                         `json:"end_at,omitempty"`
	Ongoing    bool                           `json:"ongoing,omitempty"`
	Timezone   string                         `json:"timezone"`
	UserID     int64                          `json:"user_id"`
	GroupID    int64                          `json:"group_id"`
	Multiplier string                         `json:"multiplier,omitempty"`
	Items      []ProfitRecalculationRate      `json:"items,omitempty"`
	GroupRates []ProfitRecalculationGroupRate `json:"group_rates,omitempty"`
	// Empty retains legacy consumption-based previews; upstream uses the stored
	// account-pricing base and never customer charges as the multiplier base.
	RateBasis string `json:"rate_basis,omitempty"`
	// SnapshotMaxID is assigned by the server when grouped preview membership is frozen.
	SnapshotMaxID int64 `json:"snapshot_max_id,omitempty"`
}

// ProfitRecalculationGroupRate applies once to one user's consumption in one
// group across the selected interval. A nil group is distinct from every ID.
type ProfitRecalculationGroupRate struct {
	UserID     int64  `json:"user_id"`
	GroupID    *int64 `json:"group_id"`
	Multiplier string `json:"multiplier"`
}

type ProfitRecalculationGroup struct {
	GroupKey                         string     `json:"group_key"`
	UserID                           int64      `json:"user_id"`
	UserEmail                        string     `json:"user_email"`
	GroupID                          *int64     `json:"group_id"`
	GroupName                        string     `json:"group_name"`
	RequestCount                     int64      `json:"request_count"`
	SnapshotMaxID                    int64      `json:"snapshot_max_id"`
	FirstCreatedAt                   time.Time  `json:"first_created_at"`
	LastCreatedAt                    time.Time  `json:"last_created_at"`
	Revenue                          float64    `json:"revenue"`
	RevenueExact                     string     `json:"revenue_exact"`
	Cost                             float64    `json:"cost"`
	CostExact                        string     `json:"cost_exact"`
	Profit                           float64    `json:"profit"`
	CostKnown                        bool       `json:"cost_known"`
	UpstreamBaseCost                 float64    `json:"upstream_base_cost"`
	UpstreamBaseCostExact            string     `json:"upstream_base_cost_exact"`
	UpstreamBaseKnown                bool       `json:"upstream_base_known"`
	UpstreamMultiplierMin            *string    `json:"upstream_multiplier_min"`
	UpstreamMultiplierMax            *string    `json:"upstream_multiplier_max"`
	UpstreamMultiplierCount          int64      `json:"upstream_multiplier_count"`
	UpstreamMultiplierMissingRecords int64      `json:"upstream_multiplier_missing_records"`
	UpstreamRateSource               string     `json:"upstream_rate_source"`
	UpstreamObservedAt               *time.Time `json:"upstream_observed_at"`
}

type ProfitRecalculationGroups struct {
	Items    []ProfitRecalculationGroup `json:"items"`
	Total    int64                      `json:"total"`
	Page     int                        `json:"page"`
	PageSize int                        `json:"page_size"`
}

// ProfitRecalculationRate changes exactly one usage detail, not every row in a scope.
type ProfitRecalculationRate struct {
	UsageLogID int64  `json:"usage_log_id"`
	Multiplier string `json:"multiplier"`
}

type ProfitRecalculationDetail struct {
	UsageLogID int64     `json:"usage_log_id"`
	CreatedAt  time.Time `json:"created_at"`
	UserID     int64     `json:"user_id"`
	UserEmail  string    `json:"user_email"`
	GroupID    *int64    `json:"group_id"`
	GroupName  string    `json:"group_name"`
	Model      string    `json:"model"`
	Revenue    float64   `json:"revenue"`
	Cost       float64   `json:"cost"`
	Profit     float64   `json:"profit"`
	CostKnown  bool      `json:"cost_known"`
}

type ProfitRecalculationDetails struct {
	Items    []ProfitRecalculationDetail `json:"items"`
	Total    int64                       `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"page_size"`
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
