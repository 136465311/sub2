import { expect, it, vi } from 'vitest'
import { getProfitAnalysis } from '../profit'
const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('../../client', () => ({ apiClient: { get } }))
it('gives the profit aggregate a bounded longer timeout while preserving cancellation and exact filters', async () => {
  const controller = new AbortController()
  const filters = { start_date: '2026-12-01', end_date: '2026-12-31', user_id: 11, group_id: 31, billing_type: 0 }
  const report = { summary: { revenue: 1000, estimated_cost: 700, profit: 300 } }
  get.mockResolvedValueOnce({ data: report })
  expect(await getProfitAnalysis(filters, { signal: controller.signal })).toBe(report)
  expect(get).toHaveBeenCalledWith('/admin/usage/profit-analysis', { params: filters, signal: controller.signal, timeout: 90000 })
  expect(controller.signal.aborted).toBe(false)
  controller.abort()
  expect(controller.signal.aborted).toBe(true)
})
