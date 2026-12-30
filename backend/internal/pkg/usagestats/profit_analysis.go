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
	Summary     ProfitAnalysisSummary   `json:"summary"`
	Daily       []ProfitAnalysisDaily   `json:"daily"`
	Accounts    []ProfitAnalysisAccount `json:"accounts"`
	Users       []ProfitAnalysisUser    `json:"users"`
	Groups      []ProfitAnalysisGroup   `json:"groups"`
	Models      []ProfitAnalysisModel   `json:"models"`
	CostRule    *ProfitAnalysisCostRule `json:"cost_rule,omitempty"`
	Adjustments []ProfitAdjustment      `json:"adjustments"`
}

type ProfitAnalysisSummary struct {
	Requests      int64   `json:"requests"`
	Revenue       float64 `json:"revenue"`
	EstimatedCost float64 `json:"estimated_cost"`
	// Usage profit uses only revenue with a known cost source, plus manual adjustments.
	Profit           float64 `json:"profit"`
	ManualAdjustment float64 `json:"manual_adjustment"`
	Margin           float64 `json:"margin"`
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
	Date             string  `json:"date"`
	Revenue          float64 `json:"revenue"`
	EstimatedCost    float64 `json:"estimated_cost"`
	Profit           float64 `json:"profit"`
	ManualAdjustment float64 `json:"manual_adjustment"`
}

// ProfitAdjustment is a global accounting adjustment, separate from usage billing.
type ProfitAdjustment struct {
	ID        int64     `json:"id"`
	Date      string    `json:"date"`
	Amount    float64   `json:"amount"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateProfitAdjustmentInput retains the decimal amount without float rounding.
type CreateProfitAdjustmentInput struct {
	Date      string
	Amount    string
	Note      string
	CreatedBy int64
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
