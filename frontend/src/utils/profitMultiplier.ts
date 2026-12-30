import type { ProfitAnalysisMetricRow, ProfitAnalysisReport } from '@/api/admin/profit'

export interface MultiplierRate {
  id: string
  startDate: string
  endDate: string
  multiplier: string
}

export type MultiplierValidationError = 'date' | 'rate' | 'overlap' | 'gap'

export interface MultiplierReportResult {
  report: ProfitAnalysisReport
  /** Aggregated rankings cannot be accurately repartitioned across different daily rates. */
  rankingAvailable: boolean
}

const SCALE = 1_000_000n
const MAX_MONEY = 1_000_000_000n * SCALE
const MAX_RATE = 1_000_000n * SCALE
const DAY_MS = 86_400_000

function dateTimestamp(value: string): number | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value < '0001-01-01') return null
  const date = new Date(`${value}T00:00:00Z`)
  if (!Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== value) return null
  return date.getTime()
}

function rateUnits(value: string): bigint | null {
  const text = String(value).trim()
  if (!/^\d+(?:\.\d{1,6})?$/.test(text) || text.length > 30) return null
  const [whole, fraction = ''] = text.split('.')
  const result = BigInt(whole!) * SCALE + BigInt(fraction.padEnd(6, '0'))
  return result <= MAX_RATE ? result : null
}

/** Validate inclusive calendar-date segments against the complete selected interval. */
export function validateMultiplierRates(
  rates: MultiplierRate[], startDate: string, endDate: string
): MultiplierValidationError | null {
  const firstDay = dateTimestamp(startDate)
  const lastDay = dateTimestamp(endDate)
  if (firstDay === null || lastDay === null || firstDay > lastDay) return 'date'
  if (!rates.length) return 'gap'
  const ids = new Set<string>()
  for (const rate of rates) {
    const start = dateTimestamp(rate.startDate)
    const end = dateTimestamp(rate.endDate)
    if (start === null || end === null || start > end || start < firstDay || end > lastDay) return 'date'
    if (!rate.id || ids.has(rate.id) || rateUnits(rate.multiplier) === null) return 'rate'
    ids.add(rate.id)
  }
  let next = firstDay
  for (const rate of [...rates].sort((a, b) => a.startDate.localeCompare(b.startDate))) {
    const start = dateTimestamp(rate.startDate)!
    if (start < next) return 'overlap'
    if (start > next) return 'gap'
    next = dateTimestamp(rate.endDate)! + DAY_MS
  }
  return next === lastDay + DAY_MS ? null : 'gap'
}

/** Round the decimal representation of an API number to six USD decimal places. */
function moneyUnits(value: number): bigint {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < 0 || value > 1_000_000_000) throw new Error('amount')
  const [mantissa, exponentText] = value.toString().toLowerCase().split('e')
  const [whole, fraction = ''] = mantissa!.split('.')
  const digits = BigInt(whole! + fraction)
  const shift = 6 + Number(exponentText ?? 0) - fraction.length
  const units = shift >= 0
    ? digits * 10n ** BigInt(shift)
    : (digits + 10n ** BigInt(-shift) / 2n) / 10n ** BigInt(-shift)
  if (units > MAX_MONEY) throw new Error('amount')
  return units
}

function multiply(base: bigint, rate: bigint): bigint {
  const cost = (base * rate + SCALE / 2n) / SCALE
  if (cost > MAX_MONEY) throw new Error('amount')
  return cost
}

function asNumber(value: bigint): number {
  if (value > MAX_MONEY || value < -MAX_MONEY) throw new Error('amount')
  return Number(value) / Number(SCALE)
}

function calculatedRow<T extends ProfitAnalysisMetricRow>(row: T, rate: bigint): T {
  const revenue = moneyUnits(row.revenue)
  const cost = multiply(revenue, rate)
  const profit = revenue - cost
  return {
    ...row,
    revenue: asNumber(revenue),
    estimated_cost: asNumber(cost),
    profit: asNumber(profit),
    margin: revenue > 0n ? Number(profit) / Number(revenue) : 0,
    // This mode says nothing about how much real upstream cost is known.
    cost_coverage: 0
  }
}

/**
 * Recalculate only a local view of already-consumed amounts. Original usage,
 * account costs, manual image prices and global adjustments are never changed.
 */
export function deriveMultiplierReport(source: ProfitAnalysisReport, rates: MultiplierRate[]): MultiplierReportResult {
  if (!rates.length) throw new Error('gap')
  const starts = rates.map(rate => rate.startDate).sort()
  const ends = rates.map(rate => rate.endDate).sort()
  const error = validateMultiplierRates(rates, starts[0]!, ends[ends.length - 1]!)
  if (error) throw new Error(error)
  const orderedRates = [...rates].sort((a, b) => a.startDate.localeCompare(b.startDate))
  const singleRate = rates.length === 1
  const seenDates = new Set<string>()
  let dailyRevenue = 0n
  let dailyCost = 0n
  const daily = source.daily.map(point => {
    if (dateTimestamp(point.date) === null || seenDates.has(point.date)) throw new Error('date')
    seenDates.add(point.date)
    const rate = orderedRates.find(item => item.startDate <= point.date && point.date <= item.endDate)
    if (!rate) throw new Error('gap')
    const revenue = moneyUnits(point.revenue)
    const cost = multiply(revenue, rateUnits(rate.multiplier)!)
    dailyRevenue += revenue
    dailyCost += cost
    return {
      ...point,
      revenue: asNumber(revenue),
      estimated_cost: asNumber(cost),
      profit: asNumber(revenue - cost),
      manual_adjustment: 0
    }
  })
  const revenue = moneyUnits(source.summary.revenue)
  // Daily API numbers may have sub-micro precision; tolerate only accumulated
  // rounding noise, never a genuinely missing day of paid usage.
  const difference = dailyRevenue > revenue ? dailyRevenue - revenue : revenue - dailyRevenue
  if (!singleRate && difference > BigInt(source.daily.length)) throw new Error('gap')
  const rate = rateUnits(orderedRates[0]!.multiplier)!
  const cost = singleRate ? multiply(revenue, rate) : dailyCost
  const profit = revenue - cost
  const summary = {
    ...source.summary,
    revenue: asNumber(revenue),
    estimated_cost: asNumber(cost),
    profit: asNumber(profit),
    margin: revenue > 0n ? Number(profit) / Number(revenue) : 0,
    cost_coverage: 0,
    unpriced_image_requests: 0,
    unpriced_image_revenue: 0,
    manual_adjustment: 0
  }
  return {
    rankingAvailable: singleRate,
    report: {
      ...source,
      summary,
      daily,
      accounts: singleRate ? source.accounts.map(row => calculatedRow(row, rate)) : [],
      users: singleRate ? source.users.map(row => calculatedRow(row, rate)) : [],
      groups: singleRate ? source.groups.map(row => calculatedRow(row, rate)) : [],
      models: singleRate ? source.models.map(row => calculatedRow(row, rate)) : [],
      adjustments: []
    }
  }
}

export function calculateMultiplierReport(source: ProfitAnalysisReport, rates: MultiplierRate[]): ProfitAnalysisReport {
  return deriveMultiplierReport(source, rates).report
}
