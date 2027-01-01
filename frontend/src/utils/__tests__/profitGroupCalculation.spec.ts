import { describe, expect, it } from 'vitest'
import type { ProfitRecalculationGroup } from '@/api/admin/profit'
import { calculateProfitGroups, originalProfitGroupMultiplier, profitGroupKey } from '../profitGroupCalculation'

const row = (userId: number, groupId: number | null, revenue: number, changes: Partial<ProfitRecalculationGroup> = {}): ProfitRecalculationGroup => ({ group_key: profitGroupKey(userId, groupId), user_id: userId, user_email: 'a@example.test', group_id: groupId, group_name: 'A', request_count: 45, first_created_at: '2026-12-01T00:00:00Z', last_created_at: '2026-12-02T00:00:00Z', revenue, revenue_exact: String(revenue), cost: revenue * 0.35, profit: revenue * 0.65, cost_known: true, upstream_base_cost: revenue * 0.35, upstream_base_cost_exact: String(revenue * 0.35), upstream_base_known: true, upstream_multiplier_min: '0.8', upstream_multiplier_max: '0.8', upstream_multiplier_count: 1, upstream_multiplier_missing_records: 0, upstream_rate_source: 'account', upstream_observed_at: '2026-12-02T00:00:00Z', ...changes })

describe('upstream-priced customer/group totals', () => {
  it('displays the saved account multiplier instead of deriving a rate from cost or consumption', () => {
    expect(originalProfitGroupMultiplier(row(11, 31, 1000))).toBe('0.800000')
    expect(originalProfitGroupMultiplier(row(11, 31, 1000, { cost: 680 }))).toBe('0.800000')
    expect(originalProfitGroupMultiplier(row(11, 31, 0, { cost_known: false }))).toBe('0.800000')
  })
  it('accepts saved default and zero account rates without probe freshness data', () => {
    expect(originalProfitGroupMultiplier(row(11, 31, 1000, { upstream_observed_at: null, upstream_multiplier_min: '1', upstream_multiplier_max: '1' }))).toBe('1.000000')
    expect(originalProfitGroupMultiplier(row(11, 31, 1000, { upstream_observed_at: null, upstream_multiplier_min: '0', upstream_multiplier_max: '0' }))).toBe('0.000000')
  })
  it('displays persisted corrections and multiple saved account rates without averaging', () => {
    expect(originalProfitGroupMultiplier(row(11, 31, 100, { upstream_rate_source: 'override', upstream_multiplier_min: '1.2', upstream_multiplier_max: '1.2' }))).toBe('1.200000')
    expect(originalProfitGroupMultiplier(row(11, 31, 100, { upstream_rate_source: 'mixed', upstream_multiplier_count: 2, upstream_multiplier_min: '0.5', upstream_multiplier_max: '0.8' }))).toBe('0.500000–0.800000')
    expect(originalProfitGroupMultiplier(row(11, 31, 100, { upstream_multiplier_min: '0', upstream_multiplier_max: '0' }))).toBe('0.000000')
  })
  it.each([
    { upstream_rate_source: 'unknown' as const }, { upstream_multiplier_count: 0 },
    { upstream_multiplier_min: null }, { upstream_multiplier_max: null },
    { upstream_multiplier_min: '-1' }, { upstream_multiplier_max: 'Infinity' },
    { upstream_multiplier_max: '1000001' }, { upstream_multiplier_min: '0.8', upstream_multiplier_max: '0.5' }
  ])('does not invent an account multiplier for absent or malformed source data %j', changes => {
    expect(originalProfitGroupMultiplier(row(11, 31, 100, changes))).toBeNull()
  })
  it('uses the historical upstream pricing base instead of customer consumption', () => {
    const result = calculateProfitGroups([row(11, 31, 1000)], { '11:31': '2' })
    expect(result).toMatchObject({ valid: true, revenue: 1000, cost: 700, profit: 300, margin: 0.3 })
    expect(result.items).toMatchObject([{ user_id: 11, group_id: 31, multiplier: '2', request_count: 45 }])
  })
  it('keeps different customers, groups and null groups independent', () => {
    const rows = [row(11, 31, 400), row(12, 31, 600), row(11, 32, 100), row(11, null, 50)]
    expect(calculateProfitGroups(rows, { '11:31': '0.5', '12:31': '0.8', '11:null': '0' })).toMatchObject({ valid: true, revenue: 1050, cost: 238, profit: 812 })
    expect(rows[2]!.cost).toBe(35)
  })
  it.each(['', '-1', 'NaN', 'Infinity', '1e2', '0.1234567', '1000001'])('rejects invalid selected rate %s', multiplier => {
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:31': multiplier })).toMatchObject({ valid: false, error: 'rate' })
  })
  it('supports zero and loss-making upstream multipliers', () => {
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:31': '0' })).toMatchObject({ valid: true, cost: 0, profit: 100 })
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:31': '4' })).toMatchObject({ valid: true, cost: 140, profit: -40 })
  })
  it('does not require an original account multiplier or previously known cost when the historical base is known', () => {
    expect(calculateProfitGroups([row(11, 31, 1000, { cost_known: false, upstream_rate_source: 'unknown', upstream_multiplier_min: null, upstream_multiplier_max: null, upstream_multiplier_count: 0 })], { '11:31': '2' })).toMatchObject({ valid: true, cost: 700, profit: 300 })
  })
  it.each([
    { upstream_base_known: false }, { upstream_base_cost: undefined },
    { upstream_base_cost_exact: undefined }, { upstream_base_cost: NaN },
    { upstream_base_cost: -1 }, { upstream_base_cost_exact: 'invalid' },
    { upstream_base_cost: 350, upstream_base_cost_exact: '351' }
  ])('blocks unknown or invalid historical bases instead of substituting customer consumption %j', changes => {
    expect(calculateProfitGroups([row(11, 31, 1000, changes)], { '11:31': '2' })).toMatchObject({ valid: false, error: 'basis' })
  })
  it('rounds the raw upstream total only after multiplication', () => {
    const tiny = row(11, 31, 1, { upstream_base_cost: 0.0000008, upstream_base_cost_exact: '0.0000008' })
    expect(calculateProfitGroups([tiny], { '11:31': '0.6' })).toMatchObject({ valid: true, cost: 0, revenue: 1, profit: 1 })
    const exact = '0.999999499999999999999999'
    expect(calculateProfitGroups([row(11, 31, 10, { upstream_base_cost: Number(exact), upstream_base_cost_exact: exact })], { '11:31': '1' })).toMatchObject({ valid: true, cost: 0.999999 })
  })
  it('rounds raw row profit after subtraction instead of subtracting separately rounded amounts', () => {
    const result = calculateProfitGroups([row(11, 31, 1.0000004, { upstream_base_cost: 0.5000006, upstream_base_cost_exact: '0.5000006' })], { '11:31': '1' })
    expect(result).toMatchObject({ valid: true, revenue: 1, cost: 0.500001, profit: 0.5 })
    expect(result.items[0]).toMatchObject({ revenue: 1, cost: 0.500001, profit: 0.5 })
    expect(result.margin).toBeCloseTo(0.49999960000016, 14)
  })
  it.each([
    { revenue: 0.5, base: '0.5000005', profit: -0.000001 },
    { revenue: 0.5000005, base: '0.5', profit: 0.000001 },
    { revenue: 0.5000006, base: '1.0000004', profit: -0.5 },
    { revenue: 1, base: '1.000000499999999999999999', profit: 0 },
    { revenue: 1, base: '1.000000500000000000000001', profit: -0.000001 }
  ])('matches signed half-away-from-zero profit rounding for %j', ({ revenue, base, profit }) => {
    const result = calculateProfitGroups([row(11, 31, revenue, { upstream_base_cost: Number(base), upstream_base_cost_exact: base })], { '11:31': '1' })
    expect(result).toMatchObject({ valid: true, profit })
    expect(result.items[0]!.profit).toBe(profit)
  })
  it.each(['0.0000004', '0.0000006'])('sums raw row costs before rounding totals for base %s', base => {
    const rows = [row(11, 31, 1, { upstream_base_cost: Number(base), upstream_base_cost_exact: base }), row(12, 31, 1, { upstream_base_cost: Number(base), upstream_base_cost_exact: base })]
    const result = calculateProfitGroups(rows, { '11:31': '1', '12:31': '1' })
    expect(result).toMatchObject({ valid: true, revenue: 2, cost: 0.000001, profit: 1.999999 })
    expect(result.items.map(item => item.cost)).toEqual(base === '0.0000004' ? [0, 0] : [0.000001, 0.000001])
  })
  it('combines different raw decimal scales and multipliers before rounding aggregate profit', () => {
    const rows = [row(11, 31, 1.0000004, { upstream_base_cost: 0.5000006, upstream_base_cost_exact: '0.5000006' }), row(12, 31, 2.0000003, { upstream_base_cost: 0.3333333, upstream_base_cost_exact: '0.3333333' })]
    expect(calculateProfitGroups(rows, { '11:31': '1', '12:31': '0.5' })).toMatchObject({ valid: true, revenue: 3.000001, cost: 0.666667, profit: 2.333333 })
  })
  it('rejects mismatched, duplicate or unsafe group keys and empty selections', () => {
    expect(calculateProfitGroups([row(11, 31, 100)], {}).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:32': '0.5' }).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 100), row(11, 31, 200)], { '11:31': '0.5' }).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 100, { group_key: 'bad' })], { bad: '0.5' }).valid).toBe(false)
    expect(calculateProfitGroups([row(Number.MAX_SAFE_INTEGER + 1, 31, 100)], {}).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 0, 100)], { '11:0': '0.5' }).valid).toBe(false)
  })
  it.each([NaN, Infinity, -1, 1_000_000_001])('rejects invalid customer consumption %s', revenue => {
    expect(calculateProfitGroups([row(11, 31, revenue)], { '11:31': '0.5' })).toMatchObject({ valid: false, error: 'amount' })
  })
  it.each(['-1', 'NaN', 'Infinity', '1e1000', '1'.repeat(81), '102'])('rejects malformed or mismatched exact customer consumption %s', revenue_exact => {
    expect(calculateProfitGroups([row(11, 31, 100, { revenue_exact })], { '11:31': '0.5' })).toMatchObject({ valid: false, error: 'amount' })
  })
  it('bounds extended upstream costs and aggregate totals', () => {
    expect(calculateProfitGroups([row(11, 31, 1_000_000_000)], { '11:31': '4' }).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 600_000_000), row(12, 31, 600_000_000)], { '11:31': '0', '12:31': '0' }).valid).toBe(false)
  })
  it('sums raw selected customer totals before rounding revenue', () => {
    expect(calculateProfitGroups([row(11, 31, 0.0000004), row(12, 31, 0.0000004)], { '11:31': '0', '12:31': '0' })).toMatchObject({ valid: true, revenue: 0.000001, cost: 0, profit: 0.000001 })
  })
  it('does not mutate source totals and permits optional exact customer revenue only', () => {
    const rows = [Object.freeze(row(11, 31, 1000, { revenue_exact: undefined }))]
    expect(calculateProfitGroups(rows, { '11:31': '2' })).toMatchObject({ valid: true, cost: 700 })
    expect(rows[0]!.cost).toBe(350)
  })
  it('shows no margin for zero customer consumption', () => {
    expect(calculateProfitGroups([row(11, 31, 0)], { '11:31': '0.5' })).toMatchObject({ valid: true, cost: 0, profit: 0, margin: null })
  })
})
