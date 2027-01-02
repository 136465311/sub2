package usagestats

// ProfitCorrectionExpectedGroup identifies the exact totals visible when the
// administrator confirmed a row. These are optimistic checks, never prices to
// trust or write directly. SnapshotMaxID freezes the displayed confirmation
// membership, not future membership of a newly saved effective-time rule.
type ProfitCorrectionExpectedGroup struct {
	UserID        int64  `json:"user_id"`
	GroupID       *int64 `json:"group_id"`
	SnapshotMaxID int64  `json:"snapshot_max_id"`
	RequestCount  int64  `json:"request_count"`
	Revenue       string `json:"revenue"`
	BaseCost      string `json:"base_cost"`
	Cost          string `json:"cost"`
}

// ProfitCorrectionSaveRequest persists only a profit-analysis multiplier rule.
// RequestID is an administrator-scoped idempotency key, not a preview ID.
type ProfitCorrectionSaveRequest struct {
	RequestID      string                          `json:"request_id"`
	Scope          ProfitRecalculationScope        `json:"scope"`
	ExpectedGroups []ProfitCorrectionExpectedGroup `json:"expected_groups"`
}

type ProfitCorrectionSaveInput struct {
	Request ProfitCorrectionSaveRequest
	ProfitRecalculationInput
}

type ProfitCorrectionSaveResult struct {
	RequestID      string `json:"request_id"`
	SavedGroups    int    `json:"saved_groups"`
	MatchedRecords int64  `json:"matched_records"`
	NewCost        string `json:"new_cost"`
	NewProfit      string `json:"new_profit"`
}
