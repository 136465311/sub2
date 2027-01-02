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

export interface ProfitRecalculationScope {
  start_date?: string
  end_date?: string
  start_at?: string
  end_at?: string
  ongoing?: boolean
  timezone: string
  user_id?: number
  group_id?: number
  multiplier?: string
  items?: ProfitRecalculationRate[]
  group_rates?: ProfitRecalculationGroupRate[]
  rate_basis?: 'upstream'
}

export interface ProfitRecalculationRate {
  usage_log_id: number
  multiplier: string
}

export interface ProfitRecalculationGroupRate {
  user_id: number
  group_id: number | null
  multiplier: string
}

export interface ProfitRecalculationGroup {
  group_key: string
  user_id: number
  user_email: string
  group_id: number | null
  group_name: string
  request_count: number
  snapshot_max_id?: number
  first_created_at: string
  last_created_at: string
  revenue: number
  revenue_exact?: string
  cost: number
  cost_exact?: string
  profit: number
  cost_known: boolean
  upstream_base_cost?: number
  upstream_base_cost_exact?: string
  upstream_base_known?: boolean
  upstream_multiplier_min?: string | null
  upstream_multiplier_max?: string | null
  upstream_multiplier_count?: number
  upstream_multiplier_missing_records?: number
  upstream_rate_source?: 'account' | 'override' | 'mixed' | 'unknown'
  upstream_observed_at?: string | null
}

export interface ProfitRecalculationGroups {
  items: ProfitRecalculationGroup[]
  total: number
  page: number
  page_size: number
}

export interface ProfitRecalculationDetail {
  usage_log_id: number
  created_at: string
  user_id: number
  user_email: string
  group_id: number | null
  group_name: string
  model: string
  revenue: number
  cost: number
  profit: number
  cost_known: boolean
}

export interface ProfitRecalculationDetails {
  items: ProfitRecalculationDetail[]
  total: number
  page: number
  page_size: number
}

export type ProfitRecalculationDetailsFilters = Omit<ProfitRecalculationScope, 'multiplier' | 'items' | 'group_rates' | 'rate_basis'> & { page?: number; page_size?: number }

export async function getProfitRecalculationGroups(filters: ProfitRecalculationDetailsFilters): Promise<ProfitRecalculationGroups> {
  const { data } = await apiClient.get<ProfitRecalculationGroups>('/admin/usage/profit-recalculations/groups', { params: filters })
  return data
}

export async function getProfitRecalculationDetails(filters: ProfitRecalculationDetailsFilters): Promise<ProfitRecalculationDetails> {
  const { data } = await apiClient.get<ProfitRecalculationDetails>('/admin/usage/profit-recalculations/details', { params: filters })
  return data
}

export interface ProfitRecalculationPreview {
  id: string
  scope: ProfitRecalculationScope
  matched_records: number
  revenue: number
  old_cost: number
  old_profit: number
  new_cost: number
  new_profit: number
  cost_delta: number
  profit_delta: number
  unknown_cost_records: number
  expires_at: string
  confirmed: boolean
  confirmed_at?: string | null
}

export async function previewProfitRecalculation(input: ProfitRecalculationScope): Promise<ProfitRecalculationPreview> {
  const { data } = await apiClient.post<ProfitRecalculationPreview>('/admin/usage/profit-recalculations/preview', input)
  return data
}

export async function confirmProfitRecalculation(previewId: string): Promise<ProfitRecalculationPreview> {
  const { data } = await apiClient.post<ProfitRecalculationPreview>('/admin/usage/profit-recalculations/confirm', { preview_id: previewId })
  return data
}

export interface ProfitCorrectionExpectedGroup {
  user_id: number
  group_id: number | null
  snapshot_max_id: number
  request_count: number
  revenue: string
  base_cost: string
  cost: string
}

export interface ProfitCorrectionSaveRequest {
  request_id: string
  scope: ProfitRecalculationScope
  expected_groups: ProfitCorrectionExpectedGroup[]
}

export interface ProfitCorrectionSaveResult {
  request_id: string
  saved_groups: number
  matched_records: number
  new_cost: string
  new_profit: string
}

// Direct confirmation only saves profit-analysis rules, never request prices.
// Do not fall back to the legacy request-by-request preview/confirm endpoints.
export async function saveProfitCorrections(input: ProfitCorrectionSaveRequest): Promise<ProfitCorrectionSaveResult> {
  const { data } = await apiClient.post<ProfitCorrectionSaveResult>('/admin/usage/profit-recalculations/save', input)
  return data
}

export async function getProfitAnalysis(
  filters: ProfitAnalysisFilters,
  options?: { signal?: AbortSignal }
): Promise<ProfitAnalysisReport> {
  const { data } = await apiClient.get<ProfitAnalysisReport>('/admin/usage/profit-analysis', {
    params: filters,
    signal: options?.signal,
    // Aggregating a large ledger can exceed the shared 30-second request budget.
    // Keep cancellation on scope changes, without changing other API timeouts.
    timeout: 90000
  })
  return data
}

export async function createProfitAdjustment(input: ProfitAdjustmentInput): Promise<ProfitAdjustment> {
  const { data } = await apiClient.post<ProfitAdjustment>('/admin/usage/profit-adjustments', input)
  return data
}

export const adminProfitAPI = {
  getProfitAnalysis,
  createProfitAdjustment,
  getProfitRecalculationDetails,
  getProfitRecalculationGroups,
  previewProfitRecalculation,
  confirmProfitRecalculation,
  saveProfitCorrections
}
