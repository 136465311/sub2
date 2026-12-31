import type { ProfitRecalculationDetail } from '@/api/admin/profit'

export interface ProfitRowCalculation {
  valid: boolean
  error: 'selection' | 'rate' | 'amount' | null
  items: Array<{ usage_log_id: number; multiplier: string; revenue: number; cost: number; profit: number }>
  revenue: number
  cost: number
  profit: number
  margin: number | null
}

const UNIT = 1_000_000n
const LIMIT = 1_000_000_000n * UNIT

function rateUnits(raw: string): bigint | null {
  const text = raw.trim()
  if (text.length > 20 || !/^\d+(?:\.\d{1,6})?$/.test(text)) return null
  const [whole, fraction = ''] = text.split('.')
  const units = BigInt(whole!) * UNIT + BigInt(fraction.padEnd(6, '0'))
  return units <= 1_000_000n * UNIT ? units : null
}

function amountParts(amount: number): { digits: bigint; denominator: bigint } | null {
  if (!Number.isFinite(amount) || amount < 0 || amount > 1_000_000_000) return null
  const [mantissa, exponent = '0'] = amount.toString().toLowerCase().split('e')
  const [whole, fraction = ''] = mantissa!.split('.')
  const digits = BigInt(whole! + fraction)
  const places = fraction.length - Number(exponent)
  return places >= 0 ? { digits, denominator: 10n ** BigInt(places) } : { digits: digits * 10n ** BigInt(-places), denominator: 1n }
}

const round = (numerator: bigint, denominator: bigint) => (numerator + denominator / 2n) / denominator
const number = (units: bigint) => Number(units) / Number(UNIT)

/** Edits contain ONLY selected, explicitly edited usage IDs. No aggregate rate. */
export function calculateProfitRows(rows: ProfitRecalculationDetail[], edits: Record<number, string>): ProfitRowCalculation {
  const invalid = (error: ProfitRowCalculation['error']): ProfitRowCalculation => ({ valid: false, error, items: [], revenue: 0, cost: 0, profit: 0, margin: null })
  const selected = Object.keys(edits)
  if (!selected.length) return invalid('selection')
  const byID = new Map<number, ProfitRecalculationDetail>()
  for (const row of rows) {
    if (!Number.isSafeInteger(row.usage_log_id) || row.usage_log_id <= 0 || byID.has(row.usage_log_id)) return invalid('selection')
    byID.set(row.usage_log_id, row)
  }
  const result: ProfitRowCalculation = { valid: true, error: null, items: [], revenue: 0, cost: 0, profit: 0, margin: null }
  let revenueDigits = 0n
  let revenueDenominator = 1n
  let cost = 0n
  for (const key of selected) {
    const id = Number(key)
    const row = byID.get(id)
    if (!row || !Number.isSafeInteger(id) || String(id) !== key) return invalid('selection')
    const rate = rateUnits(String(edits[id]))
    if (rate === null) return invalid('rate')
    const amount = amountParts(row.revenue)
    if (!amount) return invalid('amount')
    // Round the extended price, not the original consumption, to match numeric SQL.
    const rowCost = round(amount.digits * rate, amount.denominator)
    const rowRevenue = round(amount.digits * UNIT, amount.denominator)
    if (rowCost > LIMIT || rowRevenue > LIMIT) return invalid('amount')
    const profit = rowRevenue - rowCost
    result.items.push({ usage_log_id: id, multiplier: edits[id]!.trim(), revenue: number(rowRevenue), cost: number(rowCost), profit: number(profit) })
    if (amount.denominator > revenueDenominator) {
      revenueDigits *= amount.denominator / revenueDenominator
      revenueDenominator = amount.denominator
    }
    revenueDigits += amount.digits * (revenueDenominator / amount.denominator)
    cost += rowCost
    if (revenueDigits * UNIT > LIMIT * revenueDenominator || cost > LIMIT) return invalid('amount')
  }
  const revenue = round(revenueDigits * UNIT, revenueDenominator)
  result.revenue = number(revenue)
  result.cost = number(cost)
  result.profit = number(revenue - cost)
  result.margin = revenue > 0n ? Number(revenue - cost) / Number(revenue) : null
  return result
}
