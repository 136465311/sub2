import { describe, expect, it } from 'vitest'
import type { ProfitRecalculationGroup } from '@/api/admin/profit'
import { calculateProfitGroups, originalProfitGroupMultiplier, profitGroupKey } from '../profitGroupCalculation'

const row = (userId: number, groupId: number | null, revenue: number, changes: Partial<ProfitRecalculationGroup> = {}): ProfitRecalculationGroup => ({ group_key: profitGroupKey(userId, groupId), user_id: userId, user_email: 'a@example.test', group_id: groupId, group_name: 'A', request_count: 45, first_created_at: '2026-12-01T00:00:00Z', last_created_at: '2026-12-02T00:00:00Z', revenue, revenue_exact: String(revenue), cost: revenue * 0.35, profit: revenue * 0.65, cost_known: true, ...changes })

describe('customer/group profit totals', () => {
  it('shows the consumption-weighted previous multiplier, not the mean of historical rates', () => {
    // 400 at 0.5 + 600 at 0.8 has cost680, hence a weighted rate0.68.
    expect(originalProfitGroupMultiplier(row(11, 31, 1000, { cost: 680 }))).toBe('0.680000')
    expect(originalProfitGroupMultiplier(row(11, 31, 1000))).toBe('0.350000')
  })
  it('keeps zero-cost and loss-making original multipliers visible', () => {
    expect(originalProfitGroupMultiplier(row(11, 31, 100, { cost: 0 }))).toBe('0.000000')
    expect(originalProfitGroupMultiplier(row(11, 31, 100, { cost: 120 }))).toBe('1.200000')
  })
  it.each([
    { cost_known: false }, { revenue: 0, revenue_exact: '0' }, { cost: NaN },
    { cost: Infinity }, { cost: -1 }, { revenue_exact: 'invalid' }
  ])('does not invent an original multiplier for unavailable data %j', changes => {
    expect(originalProfitGroupMultiplier(row(11, 31, 100, changes))).toBeNull()
  })
  it('rounds the original multiplier to six decimals without mutating the group', () => {
    const source = Object.freeze(row(11, 31, 3, { cost: 1 }))
    expect(originalProfitGroupMultiplier(source)).toBe('0.333333')
    expect(source.cost).toBe(1)
    expect(originalProfitGroupMultiplier(row(11, 31, 0.0000008, { cost: 0.000001 }))).toBe('1.250000')
  })
  it('rates an entire many-request total once', () => {
    const result = calculateProfitGroups([row(11, 31, 1000)], { '11:31': '0.6' })
    expect(result).toMatchObject({ valid: true, revenue: 1000, cost: 600, profit: 400, margin: 0.4 })
    expect(result.items).toMatchObject([{ user_id: 11, group_id: 31, multiplier: '0.6', request_count: 45 }])
  })
  it('keeps different customers, groups and null groups independent', () => {
    const rows = [row(11, 31, 400), row(12, 31, 600), row(11, 32, 100), row(11, null, 50)]
    expect(calculateProfitGroups(rows, { '11:31': '0.5', '12:31': '0.8', '11:null': '0' })).toMatchObject({ valid: true, revenue: 1050, cost: 680, profit: 370 })
    expect(rows[2]!.cost).toBe(35)
  })
  it.each(['', '-1', 'NaN', 'Infinity', '1e2', '0.1234567', '1000001'])('rejects invalid selected rate %s', multiplier => {
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:31': multiplier })).toMatchObject({ valid: false, error: 'rate' })
  })
  it('supports zero and loss-making multipliers', () => {
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:31': '0' })).toMatchObject({ valid: true, cost: 0, profit: 100 })
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:31': '1.2' })).toMatchObject({ valid: true, cost: 120, profit: -20 })
  })
  it('multiplies raw group totals before rounding to six decimal places', () => {
    expect(calculateProfitGroups([row(11, 31, 0.0000008)], { '11:31': '0.6' })).toMatchObject({ valid: true, cost: 0, revenue: 0.000001, profit: 0.000001 })
    expect(calculateProfitGroups([row(11, 31, 0.000001)], { '11:31': '0.5' })).toMatchObject({ cost: 0.000001 })
    expect(calculateProfitGroups([row(11, 31, 0.1)], { '11:31': '0.2' })).toMatchObject({ cost: 0.02, profit: 0.08 })
  })
  it('prefers the exact decimal source at a floating point rounding boundary', () => {
    const exact = '0.999999499999999999999999'
    expect(calculateProfitGroups([row(11, 31, Number(exact), { revenue_exact: exact })], { '11:31': '1' })).toMatchObject({ valid: true, cost: 0.999999 })
  })
  it('rejects mismatched, duplicate or unsafe group keys and empty selections', () => {
    expect(calculateProfitGroups([row(11, 31, 100)], {}).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 100)], { '11:32': '0.5' }).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 100), row(11, 31, 200)], { '11:31': '0.5' }).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 100, { group_key: 'bad' })], { bad: '0.5' }).valid).toBe(false)
    expect(calculateProfitGroups([row(Number.MAX_SAFE_INTEGER + 1, 31, 100)], {}).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 0, 100)], { '11:0': '0.5' }).valid).toBe(false)
  })
  it.each([NaN, Infinity, -1, 1_000_000_001])('rejects invalid source total %s', revenue => {
    expect(calculateProfitGroups([row(11, 31, revenue)], { '11:31': '0.5' })).toMatchObject({ valid: false, error: 'amount' })
  })
  it.each(['-1', 'NaN', 'Infinity', '1e1000', '1'.repeat(81), '102'])('rejects malformed or mismatched exact amount %s', revenue_exact => {
    expect(calculateProfitGroups([row(11, 31, 100, { revenue_exact })], { '11:31': '0.5' })).toMatchObject({ valid: false, error: 'amount' })
  })
  it('bounds extended costs and aggregate totals', () => {
    expect(calculateProfitGroups([row(11, 31, 1_000_000_000)], { '11:31': '2' }).valid).toBe(false)
    expect(calculateProfitGroups([row(11, 31, 600_000_000), row(12, 31, 600_000_000)], { '11:31': '0', '12:31': '0' }).valid).toBe(false)
  })
  it('sums raw selected totals before rounding overall consumption', () => {
    expect(calculateProfitGroups([row(11, 31, 0.0000004), row(12, 31, 0.0000004)], { '11:31': '0', '12:31': '0' })).toMatchObject({ valid: true, revenue: 0.000001, cost: 0, profit: 0.000001 })
  })
  it('does not mutate source totals and handles a missing optional exact value', () => {
    const rows = [Object.freeze(row(11, 31, 100, { revenue_exact: undefined }))]
    expect(calculateProfitGroups(rows, { '11:31': '0.5' })).toMatchObject({ valid: true, cost: 50 })
    expect(rows[0]!.cost).toBe(35)
  })
  it('shows no margin for zero consumption', () => {
    expect(calculateProfitGroups([row(11, 31, 0)], { '11:31': '0.5' })).toMatchObject({ valid: true, cost: 0, profit: 0, margin: null })
  })
})
