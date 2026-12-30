import { describe, expect, it } from 'vitest'
import type { ProfitAnalysisReport } from '@/api/admin/profit'
import { calculateMultiplierReport, deriveMultiplierReport, validateMultiplierRates, type MultiplierRate } from '../profitMultiplier'

function rate(overrides: Partial<MultiplierRate> = {}): MultiplierRate {
  return { id: 'one', startDate: '2026-12-01', endDate: '2026-12-31', multiplier: '0.6', ...overrides }
}

function source(): ProfitAnalysisReport {
  const metrics = { requests: 10, revenue: 100, estimated_cost: 20, profit: 85, margin: 0.85, cost_coverage: 0.8, image_count: 2 }
  return {
    summary: { ...metrics, unpriced_image_requests: 2, unpriced_image_revenue: 5, manual_adjustment: 5 },
    daily: [
      { date: '2026-12-01', revenue: 40, estimated_cost: 10, profit: 35, manual_adjustment: 5 },
      { date: '2026-12-02', revenue: 60, estimated_cost: 10, profit: 50, manual_adjustment: 0 }
    ],
    accounts: [{ ...metrics, account_id: 1, account_name: 'Account A' }],
    users: [{ ...metrics, user_id: 2, email: 'customer@example.test' }],
    groups: [{ ...metrics, group_id: 3, group_name: 'Group A' }],
    models: [{ ...metrics, model: 'image-model' }],
    adjustments: [{ id: 1, date: '2026-12-01', amount: 5, note: 'Private rebate', created_at: '2026-12-01T00:00:00Z' }]
  }
}

function freezeDeep<T>(value: T): T {
  if (value && typeof value === 'object') {
    Object.values(value).forEach(freezeDeep)
    Object.freeze(value)
  }
  return value
}

describe('multiplier report calculation', () => {
  it('uses consumed amount times rate, not source account costs or adjustments', () => {
    const result = deriveMultiplierReport(source(), [rate()])
    expect(result.rankingAvailable).toBe(true)
    expect(result.report.summary).toMatchObject({ revenue: 100, estimated_cost: 60, profit: 40, margin: 0.4, manual_adjustment: 0, cost_coverage: 0, unpriced_image_requests: 0, unpriced_image_revenue: 0 })
    expect(result.report.adjustments).toEqual([])
    expect(result.report.daily.map(row => [row.estimated_cost, row.profit, row.manual_adjustment])).toEqual([[24, 16, 0], [36, 24, 0]])
  })

  it('recalculates all four existing ranking dimensions without dropping metadata', () => {
    const report = calculateMultiplierReport(source(), [rate()])
    for (const key of ['accounts', 'users', 'groups', 'models'] as const) {
      expect(report[key][0]).toMatchObject({ revenue: 100, estimated_cost: 60, profit: 40, margin: 0.4, requests: 10, image_count: 2 })
    }
    expect(report.accounts[0]!.account_name).toBe('Account A')
  })

  it('does not mutate or reuse mutable source objects', () => {
    const original = freezeDeep(source())
    const snapshot = JSON.stringify(original)
    const rates = freezeDeep([rate()])
    const report = calculateMultiplierReport(original, rates)
    expect(JSON.stringify(original)).toBe(snapshot)
    expect(report.summary).not.toBe(original.summary)
    expect(report.daily[0]).not.toBe(original.daily[0])
    expect(report.accounts[0]).not.toBe(original.accounts[0])
  })

  it('accepts zero and above-one multipliers, retaining losses', () => {
    expect(calculateMultiplierReport(source(), [rate({ multiplier: '0' })]).summary).toMatchObject({ estimated_cost: 0, profit: 100, margin: 1 })
    expect(calculateMultiplierReport(source(), [rate({ multiplier: '1.5' })]).summary).toMatchObject({ estimated_cost: 150, profit: -50, margin: -0.5 })
  })

  it('has a zero margin when no revenue exists', () => {
    const original = source()
    original.summary.revenue = 0
    original.daily = []
    expect(calculateMultiplierReport(original, [rate()]).summary).toMatchObject({ revenue: 0, estimated_cost: 0, profit: 0, margin: 0 })
  })

  it('calculates separate daily rates and disables aggregate rankings that lack daily amounts', () => {
    const rates = [rate({ endDate: '2026-12-01', multiplier: '0.5' }), rate({ id: 'two', startDate: '2026-12-02', multiplier: '0.8' })]
    const result = deriveMultiplierReport(source(), rates)
    expect(result.report.summary).toMatchObject({ revenue: 100, estimated_cost: 68, profit: 32, margin: 0.32 })
    expect(result.report.daily.map(row => row.estimated_cost)).toEqual([20, 48])
    expect(result.rankingAvailable).toBe(false)
    for (const key of ['accounts', 'users', 'groups', 'models'] as const) expect(result.report[key]).toEqual([])
  })

  it('rejects segmented totals when a paid day is absent', () => {
    const original = source()
    original.daily.pop()
    expect(() => deriveMultiplierReport(original, [rate({ endDate: '2026-12-01' }), rate({ id: 'two', startDate: '2026-12-02' })])).toThrow('gap')
  })

  it('rounds source decimal amounts and products half-up to six places', () => {
    const original = source()
    original.summary.revenue = 0.000001
    original.daily = [{ ...original.daily[0]!, revenue: 0.000001 }]
    expect(calculateMultiplierReport(original, [rate({ multiplier: '0.5' })]).summary.estimated_cost).toBe(0.000001)
    original.summary.revenue = 0.0000005
    expect(calculateMultiplierReport(original, [rate({ multiplier: '1' })]).summary.revenue).toBe(0.000001)
    original.summary.revenue = 0.1
    expect(calculateMultiplierReport(original, [rate({ multiplier: '0.2' })]).summary.estimated_cost).toBe(0.02)
  })

  it.each([NaN, Infinity, -1, 1_000_000_001])('rejects invalid source revenue %s', revenue => {
    const original = source()
    original.summary.revenue = revenue
    expect(() => calculateMultiplierReport(original, [rate()])).toThrow('amount')
  })

  it('bounds calculated costs and rejects duplicate daily dates', () => {
    expect(() => calculateMultiplierReport(source(), [rate({ multiplier: '1000000' })])).not.toThrow()
    const original = source()
    original.summary.revenue = 1_000_000_000
    expect(() => calculateMultiplierReport(original, [rate({ multiplier: '2' })])).toThrow('amount')
    original.daily.push({ ...original.daily[0]! })
    expect(() => calculateMultiplierReport(original, [rate()])).toThrow('date')
  })

  it('rejects uncovered or invalid daily dates', () => {
    const original = source()
    original.daily[0]!.date = '2026-11-30'
    expect(() => calculateMultiplierReport(original, [rate()])).toThrow('gap')
    original.daily[0]!.date = '2026-02-30'
    expect(() => calculateMultiplierReport(original, [rate()])).toThrow('date')
  })
})

describe('multiplier rate validation', () => {
  const validate = (rates: MultiplierRate[]) => validateMultiplierRates(rates, '2026-12-01', '2026-12-31')

  it('accepts unordered contiguous periods without changing their order', () => {
    const rates = [rate({ id: 'two', startDate: '2026-12-16' }), rate({ endDate: '2026-12-15' })]
    expect(validate(rates)).toBeNull()
    expect(rates[0]!.id).toBe('two')
  })

  it.each(['', 'NaN', 'Infinity', '-1', '1e2', '.5', '0.0000001', '1000000.000001'])('rejects malformed multiplier %s', multiplier => {
    expect(validate([rate({ multiplier })])).toBe('rate')
  })

  it.each(['2026-02-30', '0000-01-01', '', '2026-12-32'])('rejects malformed calendar dates %s', startDate => {
    expect(validate([rate({ startDate })])).toBe('date')
  })

  it('rejects inverted periods and rules outside the selected interval', () => {
    expect(validate([rate({ startDate: '2026-12-31', endDate: '2026-12-01' })])).toBe('date')
    expect(validate([rate({ startDate: '2026-11-30' })])).toBe('date')
    expect(validateMultiplierRates([rate()], '2026-12-31', '2026-12-01')).toBe('date')
  })

  it('rejects inclusive-date overlaps, holes and duplicate ids', () => {
    expect(validate([rate({ endDate: '2026-12-15' }), rate({ id: 'two', startDate: '2026-12-15' })])).toBe('overlap')
    expect(validate([rate({ endDate: '2026-12-15' }), rate({ id: 'two', startDate: '2026-12-17' })])).toBe('gap')
    expect(validate([rate({ endDate: '2026-12-15' }), rate({ startDate: '2026-12-16' })])).toBe('rate')
    expect(validate([rate({ startDate: '2026-12-02' })])).toBe('gap')
    expect(validate([rate({ endDate: '2026-12-30' })])).toBe('gap')
    expect(validate([])).toBe('gap')
  })
})
