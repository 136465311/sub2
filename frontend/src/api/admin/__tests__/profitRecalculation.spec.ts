import { beforeEach, describe, expect, it, vi } from 'vitest'
import { adminProfitAPI, type ProfitCorrectionSaveRequest, type ProfitRecalculationGroup, type ProfitRecalculationScope } from '../profit'

const { post, get } = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn() }))
vi.mock('../../client', () => ({ apiClient: { post, get } }))

beforeEach(() => { post.mockReset(); get.mockReset() })
describe('profit recalculation API', () => {
  it.each([
    { start_at: '2026-12-01T12:34:56+08:00', ongoing: true },
    { start_at: '2026-12-01T12:34:56+08:00', end_at: '2026-12-01T12:34:57+08:00', ongoing: false }
  ])('preserves exact timestamp-rule boundaries without converting to date-only scope %#', async interval => {
    const scope: ProfitRecalculationScope = { ...interval, timezone: 'Asia/Shanghai', user_id: 11, group_id: 31 }
    get.mockResolvedValue({ data: { items: [], total: 0, page: 1, page_size: 20 } })
    await adminProfitAPI.getProfitRecalculationGroups(scope)
    expect(get).toHaveBeenCalledWith('/admin/usage/profit-recalculations/groups', { params: scope })
    const input: ProfitCorrectionSaveRequest = { request_id: '11111111-1111-4111-8111-111111111111', scope: { ...scope, rate_basis: 'upstream', group_rates: [{ user_id: 11, group_id: 31, multiplier: '2.450000' }] }, expected_groups: [{ user_id: 11, group_id: 31, snapshot_max_id: 2, request_count: 2, revenue: '1000', base_cost: '350', cost: '350' }] }
    post.mockResolvedValue({ data: { request_id: input.request_id, saved_groups: 1, matched_records: 2, new_cost: '857.500000', new_profit: '142.500000' } })
    await adminProfitAPI.saveProfitCorrections(input)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/save', input)
    expect(input.scope).not.toHaveProperty('start_date'); expect(input.scope).not.toHaveProperty('end_date')
  })
  it('directly saves scoped analysis rules with exact aggregate strings and an idempotency key', async () => {
    const input: ProfitCorrectionSaveRequest = { request_id: '11111111-1111-4111-8111-111111111111', scope: { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11, rate_basis: 'upstream', group_rates: [{ user_id: 11, group_id: null, multiplier: '2.450000' }] }, expected_groups: [{ user_id: 11, group_id: null, snapshot_max_id: 200000, request_count: 162417, revenue: '51532.7448150000', base_cost: '18404.4572920000', cost: '47851.588959200000' }] }
    const result = { request_id: input.request_id, saved_groups: 1, matched_records: 162417, new_cost: '45090.920365', new_profit: '6441.824450' }
    post.mockResolvedValue({ data: result })
    expect(await adminProfitAPI.saveProfitCorrections(input)).toBe(result)
    expect(post).toHaveBeenCalledTimes(1)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/save', input)
    expect(get).not.toHaveBeenCalled()
  })
  it('never falls back to per-request preview or confirmation if direct saving is unavailable', async () => {
    const error = { status: 404, reason: 'NOT_FOUND' }
    post.mockRejectedValue(error)
    const input: ProfitCorrectionSaveRequest = { request_id: '11111111-1111-4111-8111-111111111111', scope: { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11, rate_basis: 'upstream', group_rates: [{ user_id: 11, group_id: 31, multiplier: '2' }] }, expected_groups: [{ user_id: 11, group_id: 31, snapshot_max_id: 2, request_count: 2, revenue: '1000', base_cost: '350', cost: '350' }] }
    await expect(adminProfitAPI.saveProfitCorrections(input)).rejects.toBe(error)
    expect(post).toHaveBeenCalledTimes(1)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/save', input)
  })
  it('sends the scoped preview request without converting multiplier precision', async () => {
    const input: ProfitRecalculationScope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'Asia/Shanghai', user_id: 11, group_id: 31, multiplier: '0.123456' }
    const response = { id: 'preview-id', scope: input }
    post.mockResolvedValue({ data: response })
    expect(await adminProfitAPI.previewProfitRecalculation(input)).toBe(response)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/preview', input)
  })
  it('confirms only the server preview identity, not client cost totals', async () => {
    const response = { id: 'preview-id', confirmed: true }
    post.mockResolvedValue({ data: response })
    expect(await adminProfitAPI.confirmProfitRecalculation('preview-id')).toBe(response)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/confirm', { preview_id: 'preview-id' })
  })
  it('queries paginated consumption details without mutating costs', async () => {
    const filters = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', group_id: 31, page: 2, page_size: 20 }
    const result = { items: [], total: 21, page: 2, page_size: 20 }
    get.mockResolvedValue({ data: result })
    expect(await adminProfitAPI.getProfitRecalculationDetails(filters)).toBe(result)
    expect(get).toHaveBeenCalledWith('/admin/usage/profit-recalculations/details', { params: filters })
    expect(post).not.toHaveBeenCalled()
  })
  it('sends only explicitly selected row ids and their separate multiplier strings', async () => {
    const input: ProfitRecalculationScope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11, group_id: 31, items: [{ usage_log_id: 1, multiplier: '0.500000' }, { usage_log_id: 2, multiplier: '0.800000' }] }
    post.mockResolvedValue({ data: { id: 'row-preview' } })
    await adminProfitAPI.previewProfitRecalculation(input)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/preview', input)
    expect(post.mock.calls[0]![1]).not.toHaveProperty('multiplier')
  })
  it('queries server-aggregated customer/group totals instead of request pages', async () => {
    const filters = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11, page: 1, page_size: 20 }
    const result = { items: [], total: 1, page: 1, page_size: 20 }
    get.mockResolvedValue({ data: result })
    expect(await adminProfitAPI.getProfitRecalculationGroups(filters)).toBe(result)
    expect(get).toHaveBeenCalledWith('/admin/usage/profit-recalculations/groups', { params: filters })
    expect(post).not.toHaveBeenCalled()
  })
  it('preserves the saved account multiplier source without requesting probe data', async () => {
    const filters = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11 }
    const item: ProfitRecalculationGroup = { group_key: '11:31', user_id: 11, user_email: 'customer@example.test', group_id: 31, group_name: 'A', request_count: 2, first_created_at: '2026-12-01T00:00:00Z', last_created_at: '2026-12-02T00:00:00Z', revenue: 1000, cost: 350, profit: 650, cost_known: true, upstream_rate_source: 'account', upstream_multiplier_min: '0.8', upstream_multiplier_max: '0.8', upstream_multiplier_count: 1, upstream_multiplier_missing_records: 0, upstream_observed_at: null }
    const result = { items: [item], total: 1, page: 1, page_size: 20 }
    get.mockResolvedValue({ data: result })
    expect(await adminProfitAPI.getProfitRecalculationGroups(filters)).toBe(result)
    expect(get).toHaveBeenCalledTimes(1)
    expect(get).toHaveBeenCalledWith('/admin/usage/profit-recalculations/groups', { params: filters })
    expect(post).not.toHaveBeenCalled()
  })
  it('preserves independent customer/group multipliers including an ungrouped total', async () => {
    const input: ProfitRecalculationScope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11, group_rates: [{ user_id: 11, group_id: 31, multiplier: '0.123456' }, { user_id: 11, group_id: null, multiplier: '0.600000' }] }
    post.mockResolvedValue({ data: { id: 'group-preview' } })
    await adminProfitAPI.previewProfitRecalculation(input)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/preview', input)
    expect(post.mock.calls[0]![1]).not.toHaveProperty('items')
    expect(post.mock.calls[0]![1]).not.toHaveProperty('multiplier')
  })
  it('sends the explicit upstream pricing basis without substituting customer consumption', async () => {
    const input: ProfitRecalculationScope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', user_id: 11, rate_basis: 'upstream', group_rates: [{ user_id: 11, group_id: 31, multiplier: '2.000000' }] }
    post.mockResolvedValue({ data: { id: 'upstream-preview', scope: input } })
    await adminProfitAPI.previewProfitRecalculation(input)
    expect(post).toHaveBeenCalledWith('/admin/usage/profit-recalculations/preview', input)
    expect(post.mock.calls[0]![1].rate_basis).toBe('upstream')
  })
})
