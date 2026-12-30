import { apiClient } from '../client'

export interface ProfitAnalysisFilters {
  start_date: string
  end_date: string
  account_id?: number
  user_id?: number
  group_id?: number
  model?: string
  billing_type?: number
  image_group_id?: number
  image_cost_per_image?: number
  timezone?: string
}

export interface ProfitAnalysisMetricRow {
  requests: number
  revenue: number
  estimated_cost: number
  profit: number
  margin: number
  cost_coverage: number
  image_count: number
}

export interface ProfitAnalysisSummary extends ProfitAnalysisMetricRow {
  unpriced_image_requests: number
  unpriced_image_revenue: number
  manual_adjustment: number
}

export interface ProfitAnalysisDailyPoint {
  date: string
  revenue: number
  estimated_cost: number
  profit: number
  manual_adjustment: number
}

export interface ProfitAdjustmentInput {
  date: string
  amount: number
  note: string
}

export interface ProfitAdjustment extends ProfitAdjustmentInput {
  id: number
  created_at: string
}

export interface ProfitAnalysisAccountRow extends ProfitAnalysisMetricRow {
  account_id: number
  account_name: string
}

export interface ProfitAnalysisUserRow extends ProfitAnalysisMetricRow {
  user_id: number
  email: string
}

export interface ProfitAnalysisGroupRow extends ProfitAnalysisMetricRow {
  group_id: number
  group_name: string
}

export interface ProfitAnalysisModelRow extends ProfitAnalysisMetricRow {
  model: string
}

export interface ProfitAnalysisReport {
  summary: ProfitAnalysisSummary
  daily: ProfitAnalysisDailyPoint[]
  accounts: ProfitAnalysisAccountRow[]
  users: ProfitAnalysisUserRow[]
  groups: ProfitAnalysisGroupRow[]
  models: ProfitAnalysisModelRow[]
  adjustments: ProfitAdjustment[]
}

export async function getProfitAnalysis(
  filters: ProfitAnalysisFilters,
  options?: { signal?: AbortSignal }
): Promise<ProfitAnalysisReport> {
  const { data } = await apiClient.get<ProfitAnalysisReport>('/admin/usage/profit-analysis', {
    params: filters,
    signal: options?.signal
  })
  return data
}

export async function createProfitAdjustment(input: ProfitAdjustmentInput): Promise<ProfitAdjustment> {
  const { data } = await apiClient.post<ProfitAdjustment>('/admin/usage/profit-adjustments', input)
  return data
}

export const adminProfitAPI = {
  getProfitAnalysis,
  createProfitAdjustment
}
