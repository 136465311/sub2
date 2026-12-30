package repository

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/shopspring/decimal"
)

func (r *usageLogRepository) CreateProfitAdjustment(ctx context.Context, input usagestats.CreateProfitAdjustmentInput) (*usagestats.ProfitAdjustment, error) {
	var result usagestats.ProfitAdjustment
	err := scanSingleRow(ctx, r.sql, `
		INSERT INTO profit_adjustments (adjustment_date, amount, note, created_by)
		VALUES ($1::date, $2::numeric, $3, $4)
		RETURNING id, TO_CHAR(adjustment_date, 'YYYY-MM-DD'), amount, note, created_at
	`, []any{input.Date, input.Amount, input.Note, input.CreatedBy}, &result.ID, &result.Date, &result.Amount, &result.Note, &result.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (r *usageLogRepository) applyProfitAdjustments(ctx context.Context, filters usagestats.ProfitAnalysisFilters, report *usagestats.ProfitAnalysisResponse) error {
	report.Adjustments = make([]usagestats.ProfitAdjustment, 0)
	// Global accounting entries cannot be attributed to a particular usage dimension.
	if filters.UserID > 0 || filters.AccountID > 0 || filters.GroupID > 0 || strings.TrimSpace(filters.Model) != "" || filters.BillingType != nil {
		return nil
	}
	location := timezone.Location()
	if filters.Timezone != "" {
		var err error
		location, err = time.LoadLocation(filters.Timezone)
		if err != nil {
			return err
		}
	}
	startDate := filters.StartTime.In(location).Format("2006-01-02")
	// The usage query has an exclusive timestamp bound. A partial final day still
	// includes that calendar day's accounting entries; exact midnight excludes it.
	endDate := filters.EndTime.In(location).Add(-time.Nanosecond).Format("2006-01-02")
	rows, err := r.sql.QueryContext(ctx, `
		SELECT id, TO_CHAR(adjustment_date, 'YYYY-MM-DD'), amount, note, created_at
		FROM profit_adjustments
		WHERE adjustment_date >= $1::date AND adjustment_date <= $2::date
		ORDER BY adjustment_date DESC, id DESC
	`, startDate, endDate)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var entry usagestats.ProfitAdjustment
		if err := rows.Scan(&entry.ID, &entry.Date, &entry.Amount, &entry.Note, &entry.CreatedAt); err != nil {
			return err
		}
		report.Adjustments = append(report.Adjustments, entry)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	mergeProfitAdjustments(report)
	return nil
}

func mergeProfitAdjustments(report *usagestats.ProfitAnalysisResponse) {
	if len(report.Adjustments) == 0 {
		return
	}
	dailyAmounts := make(map[string]decimal.Decimal)
	total := decimal.Zero
	for _, entry := range report.Adjustments {
		amount := decimal.NewFromFloat(entry.Amount)
		total = total.Add(amount)
		dailyAmounts[entry.Date] = dailyAmounts[entry.Date].Add(amount)
	}
	// Derive the original covered revenue before adding manual profit.
	coveredRevenue := report.Summary.Profit + report.Summary.EstimatedCost
	report.Summary.ManualAdjustment = total.InexactFloat64()
	report.Summary.Profit = decimal.NewFromFloat(report.Summary.Profit).Add(total).InexactFloat64()
	if coveredRevenue > 0 {
		report.Summary.Margin = report.Summary.Profit / coveredRevenue
	} else {
		report.Summary.Margin = 0
	}
	for i := range report.Daily {
		day := &report.Daily[i]
		amount, ok := dailyAmounts[day.Date]
		if !ok {
			continue
		}
		day.ManualAdjustment = amount.InexactFloat64()
		day.Profit = decimal.NewFromFloat(day.Profit).Add(amount).InexactFloat64()
		delete(dailyAmounts, day.Date)
	}
	for date, amount := range dailyAmounts {
		report.Daily = append(report.Daily, usagestats.ProfitAnalysisDaily{
			Date: date, Profit: amount.InexactFloat64(), ManualAdjustment: amount.InexactFloat64(),
		})
	}
	sort.Slice(report.Daily, func(i, j int) bool { return report.Daily[i].Date < report.Daily[j].Date })
}
