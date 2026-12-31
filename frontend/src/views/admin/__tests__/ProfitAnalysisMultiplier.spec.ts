import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProfitAnalysisView from '../ProfitAnalysisView.vue'

const { getProfitAnalysis, createProfitAdjustment, getGroups } = vi.hoisted(() => ({
  getProfitAnalysis: vi.fn(), createProfitAdjustment: vi.fn(), getGroups: vi.fn()
}))
vi.mock('@/api/admin/profit', () => ({ adminProfitAPI: { getProfitAnalysis, createProfitAdjustment } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAllIncludingInactive: getGroups }, accounts: { list: vi.fn() }, usage: { searchUsers: vi.fn() } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-chartjs', () => ({ Line: { props: ['data', 'options'], template: '<div data-test="trend" />' } }))

const wrappers: VueWrapper[] = []
beforeEach(() => {
  getGroups.mockReset().mockResolvedValue([{ id: 31, name: 'Group A' }])
  const metrics = { requests: 2, revenue: 1000, estimated_cost: 350, profit: 650, margin: 0.65, cost_coverage: 1, image_count: 0 }
  getProfitAnalysis.mockReset().mockResolvedValue({ summary: { ...metrics, profit: 630, manual_adjustment: -20 }, daily: [], accounts: [], users: [], groups: [], models: [], adjustments: [] })
  createProfitAdjustment.mockReset()
})
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

async function view(url = '/admin/profit-analysis') {
  const router = createRouter({ history: createMemoryHistory(), routes: ['/admin/profit-analysis', '/admin/profit-recalculation', '/admin/profit-calculator'].map(path => ({ path, component: { template: '<div />' } })) })
  await router.push(url)
  await router.isReady()
  const wrapper = mount(ProfitAnalysisView, { global: { plugins: [router], stubs: { DateRangePicker: { props: ['startDate', 'endDate'], template: '<div />' }, Icon: true, LoadingSpinner: true } } })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('Profit overview after separating scoped calculation workflows', () => {
  it('links to separate real-recalculation and read-only calculation pages', async () => {
    const wrapper = await view()
    const links = wrapper.get('[data-test="profit-page-nav"]').findAll('a')
    expect(links.map(link => link.attributes('href'))).toEqual(['/admin/profit-analysis', '/admin/profit-recalculation', '/admin/profit-calculator'])
    expect(links[0]!.attributes('aria-current')).toBe('page')
    expect(wrapper.find('[data-test="profit-cost-mode"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="calculation-settings"]').exists()).toBe(false)
    expect(createProfitAdjustment).not.toHaveBeenCalled()
  })
  it('keeps real summary values and internal adjustments without a whole-report multiplier', async () => {
    const wrapper = await view()
    expect(wrapper.text()).toContain('$350.0000')
    expect(wrapper.text()).toContain('$630.0000')
    const details = wrapper.get('[data-test="profit-internal-adjustments"]')
    expect(details.element.tagName).toBe('DETAILS')
    expect(details.attributes('open')).toBeUndefined()
    expect(details.element.firstElementChild?.tagName).toBe('SUMMARY')
    expect(details.find('[data-test="adjustment-form"]').exists()).toBe(true)
  })
  it('reloads the confirmed scope from the overview URL', async () => {
    await view('/admin/profit-analysis?start_date=2026-12-01&end_date=2026-12-02&user_id=11&group_id=31')
    expect(getProfitAnalysis).toHaveBeenCalledWith(expect.objectContaining({ start_date: '2026-12-01', end_date: '2026-12-02', user_id: 11, group_id: 31 }), expect.anything())
  })
  it('ignores malformed return-scope query values', async () => {
    await view('/admin/profit-analysis?start_date=2026-02-30&end_date=2026-12-02&user_id=-1&group_id=NaN')
    const filters = getProfitAnalysis.mock.calls[0]![0]
    expect(filters.start_date).not.toBe('2026-02-30')
    expect(filters.user_id).toBeUndefined()
    expect(filters.group_id).toBeUndefined()
  })
})
