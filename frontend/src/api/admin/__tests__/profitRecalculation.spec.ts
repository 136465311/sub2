import { beforeEach, describe, expect, it, vi } from 'vitest'
import { adminProfitAPI, type ProfitRecalculationGroup, type ProfitRecalculationScope } from '../profit'

const { post, get } = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn() }))
vi.mock('../../client', () => ({ apiClient: { post, get } }))

beforeEach(() => { post.mockReset(); get.mockReset() })
describe('profit recalculation API', () => {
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
