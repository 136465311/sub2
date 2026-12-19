import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import PoolDashboardView from '../PoolDashboardView.vue'

const mocks = vi.hoisted(() => ({ access: vi.fn(), usage: vi.fn(), trace: vi.fn() }))
vi.mock('@/api/poolDashboard', () => ({ poolDashboardAPI: mocks }))
vi.mock('vue-router', () => ({ useRoute: () => ({ params: { groupId: '31' } }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/utils/apiError', () => ({ extractApiErrorMessage: (_error: unknown, fallback: string) => fallback }))

const wrappers: VueWrapper[] = []
async function render() {
  const wrapper = mount(PoolDashboardView, {
    global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } }
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
function summary(wrapper: VueWrapper) {
  return wrapper.get('div.grid.gap-4.sm\\:grid-cols-2.xl\\:grid-cols-3')
}

beforeEach(() => {
  vi.clearAllMocks()
  mocks.access.mockResolvedValue([{ group_id: 31, group_name: 'CCMAX', allow_body: true }])
  mocks.usage.mockResolvedValue({ data: { count: 2, accounts: [
    { id: 1, email: 'fixture@example.invalid', schedulable: true, nearLimit: false, utilization5hPct: 25, todayCost: 39.98, todayRequests: 4732, todayTokens: 4701954 },
    { id: 2, email: 'other@example.invalid', schedulable: false, nearLimit: true }
  ] } })
  mocks.trace.mockResolvedValue({ data: { request_id: 'upstream-fixture', mapped_from_platform_request_id: true } })
})
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

describe('PoolDashboardView summary cards', () => {
  it('removes only the three aggregate daily cards even when daily metrics are populated', async () => {
    const wrapper = await render()
    const grid = summary(wrapper)
    expect(grid.element.children).toHaveLength(3)
    for (const key of ['todayCost', 'todayRequests', 'todayTokens']) {
      expect(grid.text()).not.toContain(`poolDashboard.${key}`)
    }
    expect(grid.text()).not.toContain('poolDashboard.today')
    expect(grid.text()).toContain('poolDashboard.poolAccounts')
    expect(grid.text()).toContain('poolDashboard.schedulableAccounts')
    expect(grid.text()).toContain('poolDashboard.nearLimitAccounts')
    const cards = Array.from(grid.element.children)
    expect(cards.map(card => card.querySelector('.text-3xl')?.textContent)).toEqual(['2', '1', '1'])
    expect(wrapper.text()).toContain('poolDashboard.quotaTitle')
    expect(wrapper.text()).toContain('poolDashboard.quota5h')
    expect(wrapper.text()).toContain('poolDashboard.traceTitle')
    expect(wrapper.text()).toContain('today Cost')
    expect(wrapper.text()).not.toContain('fixture@example.invalid')
  })

  it('keeps manual refresh and trace queries including the body permission', async () => {
    const wrapper = await render()
    const refresh = wrapper.findAll('button').find(button => button.text().includes('poolDashboard.refresh'))!
    await refresh.trigger('click')
    await flushPromises()
    expect(mocks.usage).toHaveBeenLastCalledWith(31, true)
    await wrapper.get('input[type="text"]').setValue('platform-fixture')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.trace).toHaveBeenCalledWith(31, { request_id: 'platform-fixture', include_body: true })
    expect(wrapper.text()).toContain('upstream-fixture')
    expect(summary(wrapper).element.children).toHaveLength(3)
  })

  it('does not show the body toggle without permission and handles empty pools', async () => {
    mocks.access.mockResolvedValue([{ group_id: 31, group_name: 'CCMAX', allow_body: false }])
    mocks.usage.mockResolvedValue({ accounts: [], count: 0 })
    const wrapper = await render()
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false)
    expect(summary(wrapper).element.children).toHaveLength(3)
    expect(wrapper.text()).toContain('poolDashboard.emptyAccounts')
    expect(wrapper.text()).toContain('poolDashboard.traceTitle')
  })

  it('keeps the access gate and does not request usage without a grant', async () => {
    mocks.access.mockResolvedValue([])
    const wrapper = await render()
    expect(wrapper.text()).toContain('poolDashboard.noAccess')
    expect(wrapper.find('div.grid.gap-4.sm\\:grid-cols-2.xl\\:grid-cols-3').exists()).toBe(false)
    expect(mocks.usage).not.toHaveBeenCalled()
  })
})
