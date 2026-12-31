import { describe, expect, it } from 'vitest'
import type { ProfitRecalculationDetail } from '@/api/admin/profit'
import { calculateProfitRows } from '../profitRowCalculation'

const row = (id: number, revenue: number): ProfitRecalculationDetail => ({ usage_log_id: id, created_at: '2026-12-01T00:00:00Z', user_id: 11, user_email: 'a@example.test', group_id: 31, group_name: 'A', model: 'test', revenue, cost: revenue * 0.35, profit: revenue * 0.65, cost_known: true })

describe('per-detail profit calculations', () => {
  it('applies different rates to each explicitly selected row', () => {
    expect(calculateProfitRows([row(1, 400), row(2, 600)], { 1: '0.5', 2: '0.8' })).toMatchObject({ valid: true, revenue: 1000, cost: 680, profit: 320, margin: 0.32 })
  })
  it('excludes untouched rows and never mutates source costs', () => {
    const rows = [Object.freeze(row(1, 400)), Object.freeze(row(2, 600))]
    const result = calculateProfitRows(rows, { 1: '0.5' })
    expect(result).toMatchObject({ valid: true, revenue: 400, cost: 200, profit: 200 })
    expect(result.items.map(item => item.usage_log_id)).toEqual([1])
    expect(rows[1]!.cost).toBe(210)
  })
  it.each(['', '-1', 'NaN', 'Infinity', '1e2', '0.0000001', '1000001'])('rejects invalid row rate %s', multiplier => {
    expect(calculateProfitRows([row(1, 100)], { 1: multiplier })).toMatchObject({ valid: false, error: 'rate' })
  })
  it('accepts zero and loss-making rates without clamping', () => {
    expect(calculateProfitRows([row(1, 100)], { 1: '0' })).toMatchObject({ cost: 0, profit: 100 })
    expect(calculateProfitRows([row(1, 100)], { 1: '1.2' })).toMatchObject({ cost: 120, profit: -20 })
  })
  it('matches decimal extended-price rounding without prematurely rounding consumption', () => {
    expect(calculateProfitRows([row(1, 0.0000004)], { 1: '2' })).toMatchObject({ valid: true, cost: 0.000001 })
    expect(calculateProfitRows([row(1, 0.000001)], { 1: '0.5' })).toMatchObject({ valid: true, cost: 0.000001 })
    expect(calculateProfitRows([row(1, 0.1)], { 1: '0.2' })).toMatchObject({ cost: 0.02, profit: 0.08 })
  })
  it('rejects missing, repeated or unsafe IDs and empty selections', () => {
    expect(calculateProfitRows([row(1, 100)], {}).valid).toBe(false)
    expect(calculateProfitRows([row(1, 100)], { 2: '0.5' }).valid).toBe(false)
    expect(calculateProfitRows([row(1, 100), row(1, 200)], { 1: '0.5' }).valid).toBe(false)
    expect(calculateProfitRows([row(Number.MAX_SAFE_INTEGER + 1, 100)], {}).valid).toBe(false)
  })
  it.each([NaN, Infinity, -1, 1_000_000_001])('rejects invalid source amount %s', revenue => {
    expect(calculateProfitRows([row(1, revenue)], { 1: '0.5' })).toMatchObject({ valid: false, error: 'amount' })
  })
  it('bounds extended costs and total amounts', () => {
    expect(calculateProfitRows([row(1, 1_000_000_000)], { 1: '2' }).valid).toBe(false)
    expect(calculateProfitRows([row(1, 600_000_000), row(2, 600_000_000)], { 1: '0', 2: '0' }).valid).toBe(false)
  })
  it('rounds total consumption only after summing, matching the server preview', () => {
    expect(calculateProfitRows([row(1, 0.0000004), row(2, 0.0000004)], { 1: '0', 2: '0' })).toMatchObject({ valid: true, revenue: 0.000001, cost: 0, profit: 0.000001 })
  })
  it('shows no margin for zero consumption', () => {
    expect(calculateProfitRows([row(1, 0)], { 1: '0.5' })).toMatchObject({ valid: true, cost: 0, profit: 0, margin: null })
  })
})
