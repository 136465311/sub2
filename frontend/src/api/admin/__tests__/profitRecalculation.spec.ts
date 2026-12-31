import { beforeEach, describe, expect, it, vi } from 'vitest'
import { adminProfitAPI, type ProfitRecalculationScope } from '../profit'

const { post } = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('../../client', () => ({ apiClient: { post } }))

beforeEach(() => post.mockReset())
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
})
