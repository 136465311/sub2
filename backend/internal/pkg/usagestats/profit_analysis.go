package usagestats

import "time"

// ProfitAnalysisFilters scopes a read-only profit analysis query.
type ProfitAnalysisFilters struct {
	StartTime         time.Time
	EndTime           time.Time
	Timezone          string
	UserID            int64
	AccountID         int64
	GroupID           int64
	Model             string
	BillingType       *int8
	ImageGroupID      int64
	ImageCostPerImage *float64
}

// ProfitAnalysisResponse contains billable usage revenue and estimated upstream cost.
type ProfitAnalysisResponse struct {
	Summary  ProfitAnalysisSummary    `json:"summary"`
	Daily    []ProfitAnalysisDaily   `json:"daily"`
	Accounts []ProfitAnalysisAccount `json:"accounts"`
	Users    []ProfitAnalysisUser    `json:"users"`
	Groups   []ProfitAnalysisGroup   `json:"groups"`
	Models   []ProfitAnalysisModel   `json:"models"`
	CostRule *ProfitAnalysisCostRule `json:"cost_rule,omitempty"`
}

type ProfitAnalysisSummary struct {
	Requests                 int64   `json:"requests"`
	Revenue                  float64 `json:"revenue"`
	EstimatedCost            float64 `json:"estimated_cost"`
	// Profit and margin use only revenue with a known cost source.
	Profit                   float64 `json:"profit"`
	Margin                   float64 `json:"margin"`
	// CostCoverage is the share of revenue with an estimated cost.
	CostCoverage             float64 `json:"cost_coverage"`
	UnpricedImageRequests    int64   `json:"unpriced_image_requests"`
	UnpricedImageRevenue     float64 `json:"unpriced_image_revenue"`
	ImageCostOverrideApplied bool    `json:"image_cost_override_applied"`
}

type ProfitAnalysisMetrics struct {
	Requests      int64   `json:"requests"`
	Revenue       float64 `json:"revenue"`
	EstimatedCost float64 `json:"estimated_cost"`
	Profit        float64 `json:"profit"`
	Margin        float64 `json:"margin"`
	CostCoverage  float64 `json:"cost_coverage"`
	ImageCount    int64   `json:"image_count"`
}

type ProfitAnalysisDaily struct {
	Date          string  `json:"date"`
	Revenue       float64 `json:"revenue"`
	EstimatedCost float64 `json:"estimated_cost"`
	Profit        float64 `json:"profit"`
}

type ProfitAnalysisAccount struct {
	AccountID   int64  `json:"account_id"`
	AccountName string `json:"account_name"`
	ProfitAnalysisMetrics
}

type ProfitAnalysisUser struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	ProfitAnalysisMetrics
}

type ProfitAnalysisGroup struct {
	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name"`
	ProfitAnalysisMetrics
}

type ProfitAnalysisModel struct {
	Model string `json:"model"`
	ProfitAnalysisMetrics
}

type ProfitAnalysisCostRule struct {
	Type         string  `json:"type"`
	GroupID      int64   `json:"group_id"`
	CostPerImage float64 `json:"cost_per_image"`
	Applied      bool    `json:"applied"`
}
