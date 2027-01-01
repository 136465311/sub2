import type { ProfitRecalculationGroup, ProfitRecalculationGroupRate } from '@/api/admin/profit'

export interface ProfitGroupCalculation {
  valid: boolean
  error: 'selection' | 'rate' | 'amount' | 'basis' | null
  items: Array<ProfitRecalculationGroupRate & { group_key: string; request_count: number; revenue: number; cost: number; profit: number }>
  revenue: number
  cost: number
  profit: number
  margin: number | null
}

const UNIT = 1_000_000n
const LIMIT = 1_000_000_000n * UNIT
type DecimalParts = { digits: bigint; denominator: bigint }
export const profitGroupKey = (userId: number, groupId: number | null) => `${userId}:${groupId ?? 'null'}`
const validID = (id: number) => Number.isSafeInteger(id) && id > 0

function rateUnits(raw: string): bigint | null {
  const text = raw.trim()
  if (text.length > 20 || !/^\d+(?:\.\d{1,6})?$/.test(text)) return null
  const [whole, fraction = ''] = text.split('.')
  const units = BigInt(whole!) * UNIT + BigInt(fraction.padEnd(6, '0'))
  return units <= 1_000_000n * UNIT ? units : null
}

function amountParts(amount: number, exact?: string): DecimalParts | null {
  if (!Number.isFinite(amount) || amount < 0 || amount > 1_000_000_000) return null
  const raw = exact ?? amount.toString()
  if (typeof raw !== 'string' || raw.length > 80 || !/^\d+(?:\.\d+)?(?:e[+-]?\d{1,3})?$/i.test(raw)) return null
  const [mantissa, exponent = '0'] = raw.toLowerCase().split('e')
  const [whole, fraction = ''] = mantissa!.split('.')
  const digits = BigInt(whole! + fraction)
  const places = fraction.length - Number(exponent)
  if (Math.abs(places) > 40) return null
  const value = places >= 0 ? { digits, denominator: 10n ** BigInt(places) } : { digits: digits * 10n ** BigInt(-places), denominator: 1n }
  if (value.digits * UNIT > LIMIT * value.denominator) return null
  // Both fields describe the same source total; never calculate a hidden amount.
  if (exact !== undefined && Number(raw) !== amount) return null
  return value
}

// Decimal.StringFixed(6) on the server rounds half away from zero, including
// negative profit. BigInt division itself truncates towards zero.
const round = (numerator: bigint, denominator: bigint) => numerator < 0n ? -((-numerator + denominator / 2n) / denominator) : (numerator + denominator / 2n) / denominator
const number = (units: bigint) => Number(units) / Number(UNIT)
const rounded = (value: DecimalParts) => round(value.digits * UNIT, value.denominator)
// All source denominators are powers of ten, so the larger is a common scale.
function combine(left: DecimalParts, right: DecimalParts, subtract = false): DecimalParts {
  const denominator = left.denominator > right.denominator ? left.denominator : right.denominator
  return { digits: left.digits * (denominator / left.denominator) + (subtract ? -right.digits : right.digits) * (denominator / right.denominator), denominator }
}

function savedRate(raw: string | null | undefined): bigint | null {
  if (typeof raw !== 'string' || raw.length > 50 || !/^\d+(?:\.\d{1,30})?$/.test(raw)) return null
  const amount = amountParts(Number(raw), raw)
  if (!amount || amount.digits > 1_000_000n * amount.denominator) return null
  return round(amount.digits * UNIT, amount.denominator)
}

const formattedRate = (units: bigint) => `${units / UNIT}.${(units % UNIT).toString().padStart(6, '0')}`

/** Saved account configuration or scoped correction; never probe data or a cost/revenue ratio. */
export function originalProfitGroupMultiplier(row: ProfitRecalculationGroup): string | null {
  if (!['account', 'override', 'mixed'].includes(row.upstream_rate_source ?? '') || !Number.isSafeInteger(row.upstream_multiplier_count) || (row.upstream_multiplier_count ?? 0) <= 0) return null
  const minimum = savedRate(row.upstream_multiplier_min)
  const maximum = savedRate(row.upstream_multiplier_max)
  if (minimum === null || maximum === null || minimum > maximum) return null
  if (row.upstream_multiplier_count === 1) return formattedRate(minimum)
  return `${formattedRate(minimum)}–${formattedRate(maximum)}`
}

/** Each selected row is the complete (customer, group) total, never one request or one page fragment. */
export function calculateProfitGroups(rows: ProfitRecalculationGroup[], edits: Record<string, string>): ProfitGroupCalculation {
  const invalid = (error: ProfitGroupCalculation['error']): ProfitGroupCalculation => ({ valid: false, error, items: [], revenue: 0, cost: 0, profit: 0, margin: null })
  const selected = Object.keys(edits)
  if (!selected.length) return invalid('selection')
  const byKey = new Map<string, ProfitRecalculationGroup>()
  for (const row of rows) {
    if (!validID(row.user_id) || (row.group_id !== null && !validID(row.group_id)) || row.group_key !== profitGroupKey(row.user_id, row.group_id) || byKey.has(row.group_key) || !Number.isSafeInteger(row.request_count) || row.request_count <= 0) return invalid('selection')
    byKey.set(row.group_key, row)
  }
  const result: ProfitGroupCalculation = { valid: true, error: null, items: [], revenue: 0, cost: 0, profit: 0, margin: null }
  let rawRevenue: DecimalParts = { digits: 0n, denominator: 1n }
  let rawCost: DecimalParts = { digits: 0n, denominator: 1n }
  for (const key of selected) {
    const row = byKey.get(key)
    if (!row) return invalid('selection')
    const rate = rateUnits(String(edits[key]))
    if (rate === null) return invalid('rate')
    const amount = amountParts(row.revenue, row.revenue_exact)
    if (!amount) return invalid('amount')
    if (row.upstream_base_known !== true) return invalid('basis')
    const basis = typeof row.upstream_base_cost === 'number' && typeof row.upstream_base_cost_exact === 'string' ? amountParts(row.upstream_base_cost, row.upstream_base_cost_exact) : null
    if (!basis) return invalid('basis')
    // Customer consumption is revenue only. Apply the upstream base multiplier
    // to the historical account-pricing base, preserving its recorded pricing.
    const cost: DecimalParts = { digits: basis.digits * rate, denominator: basis.denominator * UNIT }
    const groupCost = rounded(cost)
    const groupRevenue = rounded(amount)
    const groupProfit = rounded(combine(amount, cost, true))
    if (groupCost > LIMIT || groupRevenue > LIMIT) return invalid('amount')
    result.items.push({ group_key: key, user_id: row.user_id, group_id: row.group_id, multiplier: edits[key]!.trim(), request_count: row.request_count, revenue: number(groupRevenue), cost: number(groupCost), profit: number(groupProfit) })
    rawRevenue = combine(rawRevenue, amount)
    rawCost = combine(rawCost, cost)
    if (rawRevenue.digits * UNIT > LIMIT * rawRevenue.denominator || rawCost.digits * UNIT > LIMIT * rawCost.denominator) return invalid('amount')
  }
  const rawProfit = combine(rawRevenue, rawCost, true)
  result.revenue = number(rounded(rawRevenue))
  result.cost = number(rounded(rawCost))
  result.profit = number(rounded(rawProfit))
  result.margin = rawRevenue.digits > 0n ? Number(rawProfit.digits * rawRevenue.denominator) / Number(rawProfit.denominator * rawRevenue.digits) : null
  return result
}
