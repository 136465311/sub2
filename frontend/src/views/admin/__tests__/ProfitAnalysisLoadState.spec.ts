import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProfitAnalysisView from '../ProfitAnalysisView.vue'

const { getProfitAnalysis, showError } = vi.hoisted(() => ({ getProfitAnalysis: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/admin/profit', () => ({ adminProfitAPI: { getProfitAnalysis, createProfitAdjustment: vi.fn() } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAllIncludingInactive: vi.fn().mockResolvedValue([]) }, accounts: { list: vi.fn() }, usage: { searchUsers: vi.fn() } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError }) }))
vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
vi.mock('vue-chartjs', () => ({ Line: { template: '<div />' } }))
const dates = { name: 'DateRangePicker', props: ['startDate', 'endDate'], emits: ['change'], template: '<div />' }
const wrappers: VueWrapper[] = []
const report = () => ({ summary: { requests: 2, revenue: 1000, estimated_cost: 700, profit: 300, margin: 0.3, cost_coverage: 1, manual_adjustment: 0 }, daily: [], accounts: [], users: [], groups: [], models: [], adjustments: [] })
beforeEach(() => { getProfitAnalysis.mockReset(); showError.mockReset() })
afterEach(() => { wrappers.splice(0).forEach(w => w.unmount()) })
async function view() {
  const w = mount(ProfitAnalysisView, { global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, ProfitPageNav: true, DateRangePicker: dates, Icon: true, LoadingSpinner: true, Select: true } } })
  wrappers.push(w); await flushPromises(); return w
}
it.each([{ status: 0, code: 'ERR_NETWORK' }, { status: 0, code: 'ECONNABORTED' }])('does not display a failed initial load as zero profit: %j', async failure => {
  getProfitAnalysis.mockRejectedValueOnce(failure).mockResolvedValueOnce(report())
  const w = await view()
  expect(w.get('[data-test="profit-load-error"]').text()).toContain(failure.code === 'ECONNABORTED' ? 'loadTimedOut' : 'loadNetworkFailed')
  expect(w.get('[data-test="profit-metrics"]').text()).not.toContain('$0.0000')
  expect(w.get('[data-test="profit-metrics"]').text()).toContain('—')
  await w.get('[data-test="retry-profit-report"]').trigger('click'); await flushPromises()
  expect(w.find('[data-test="profit-load-error"]').exists()).toBe(false)
  expect(w.get('[data-test="profit-metrics"]').text()).toContain('$300.0000')
})
it('retains a successful same-filter report when refreshing fails, with a stale-data warning', async () => {
  getProfitAnalysis.mockResolvedValueOnce(report()).mockRejectedValueOnce({ status: 0, code: 'ERR_NETWORK' })
  const w = await view()
  const refresh = w.findAll('button').find(button => button.text().includes('admin.profitAnalysis.refresh'))!
  await refresh.trigger('click'); await flushPromises()
  expect(w.get('[data-test="profit-metrics"]').text()).toContain('$300.0000')
  expect(w.get('[data-test="profit-stale-notice"]').text()).toContain('showingLastLoaded')
})
it('does not show a previous scope result when a changed time range fails to load', async () => {
  getProfitAnalysis.mockResolvedValueOnce(report()).mockRejectedValueOnce({ status: 0, code: 'ERR_NETWORK' })
  const w = await view()
  w.findComponent(dates).vm.$emit('change', { startDate: '2026-01-01', endDate: '2026-01-02' }); await flushPromises()
  expect(w.get('[data-test="profit-metrics"]').text()).not.toContain('$300.0000')
  expect(w.find('[data-test="profit-stale-notice"]').exists()).toBe(false)
})
it('still displays actual zeroes when a successful report contains zero activity', async () => {
  const empty = report(); Object.assign(empty.summary, { requests: 0, revenue: 0, estimated_cost: 0, profit: 0, margin: 0 })
  getProfitAnalysis.mockResolvedValueOnce(empty)
  const w = await view()
  expect(w.find('[data-test="profit-load-error"]').exists()).toBe(false)
  expect(w.get('[data-test="profit-metrics"]').text()).toContain('$0.0000')
})
