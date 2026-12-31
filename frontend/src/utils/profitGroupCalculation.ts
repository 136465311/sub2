import type { ProfitRecalculationGroup, ProfitRecalculationGroupRate } from '@/api/admin/profit'

export interface ProfitGroupCalculation {
  valid: boolean
  error: 'selection' | 'rate' | 'amount' | null
  items: Array<ProfitRecalculationGroupRate & { group_key: string; request_count: number; revenue: number; cost: number; profit: number }>
  revenue: number
  cost: number
  profit: number
  margin: number | null
}

const UNIT = 1_000_000n
const LIMIT = 1_000_000_000n * UNIT
export const profitGroupKey = (userId: number, groupId: number | null) => `${userId}:${groupId ?? 'null'}`
const validID = (id: number) => Number.isSafeInteger(id) && id > 0

function rateUnits(raw: string): bigint | null {
  const text = raw.trim()
  if (text.length > 20 || !/^\d+(?:\.\d{1,6})?$/.test(text)) return null
  const [whole, fraction = ''] = text.split('.')
  const units = BigInt(whole!) * UNIT + BigInt(fraction.padEnd(6, '0'))
  return units <= 1_000_000n * UNIT ? units : null
}

function amountParts(row: ProfitRecalculationGroup): { digits: bigint; denominator: bigint } | null {
  if (!Number.isFinite(row.revenue) || row.revenue < 0 || row.revenue > 1_000_000_000) return null
  const raw = row.revenue_exact ?? row.revenue.toString()
  if (typeof raw !== 'string' || raw.length > 80 || !/^\d+(?:\.\d+)?(?:e[+-]?\d{1,3})?$/i.test(raw)) return null
  const [mantissa, exponent = '0'] = raw.toLowerCase().split('e')
  const [whole, fraction = ''] = mantissa!.split('.')
  const digits = BigInt(whole! + fraction)
  const places = fraction.length - Number(exponent)
  if (Math.abs(places) > 40) return null
  const value = places >= 0 ? { digits, denominator: 10n ** BigInt(places) } : { digits: digits * 10n ** BigInt(-places), denominator: 1n }
  if (value.digits * UNIT > LIMIT * value.denominator) return null
  // Both fields describe the same source total; never calculate a hidden amount.
  if (row.revenue_exact !== undefined && Number(raw) !== row.revenue) return null
  return value
}

const round = (numerator: bigint, denominator: bigint) => (numerator + denominator / 2n) / denominator
const number = (units: bigint) => Number(units) / Number(UNIT)

/** Read-only effective historical rate, weighted by consumption, not a saved rule. */
export function originalProfitGroupMultiplier(row: ProfitRecalculationGroup): string | null {
  if (!row.cost_known) return null
  const revenue = amountParts(row)
  const cost = amountParts({ ...row, revenue: row.cost, revenue_exact: undefined })
  if (!revenue || !cost || revenue.digits === 0n) return null
  const units = round(cost.digits * revenue.denominator * UNIT, cost.denominator * revenue.digits)
  return `${units / UNIT}.${(units % UNIT).toString().padStart(6, '0')}`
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
  let revenueDigits = 0n
  let revenueDenominator = 1n
  let cost = 0n
  for (const key of selected) {
    const row = byKey.get(key)
    if (!row) return invalid('selection')
    const rate = rateUnits(String(edits[key]))
    if (rate === null) return invalid('rate')
    const amount = amountParts(row)
    if (!amount) return invalid('amount')
    // Backend allocates costs with cumulative rounding; this equals ROUND6(SUM(consumption) * rate).
    const groupCost = round(amount.digits * rate, amount.denominator)
    const groupRevenue = round(amount.digits * UNIT, amount.denominator)
    if (groupCost > LIMIT || groupRevenue > LIMIT) return invalid('amount')
    result.items.push({ group_key: key, user_id: row.user_id, group_id: row.group_id, multiplier: edits[key]!.trim(), request_count: row.request_count, revenue: number(groupRevenue), cost: number(groupCost), profit: number(groupRevenue - groupCost) })
    if (amount.denominator > revenueDenominator) {
      revenueDigits *= amount.denominator / revenueDenominator
      revenueDenominator = amount.denominator
    }
    revenueDigits += amount.digits * (revenueDenominator / amount.denominator)
    cost += groupCost
    if (revenueDigits * UNIT > LIMIT * revenueDenominator || cost > LIMIT) return invalid('amount')
  }
  const revenue = round(revenueDigits * UNIT, revenueDenominator)
  result.revenue = number(revenue)
  result.cost = number(cost)
  result.profit = number(revenue - cost)
  result.margin = revenue > 0n ? Number(revenue - cost) / Number(revenue) : null
  return result
}
