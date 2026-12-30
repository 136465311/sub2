import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'

import type { ProfitAnalysisFilters, ProfitAnalysisReport } from '@/api/admin/profit'
import Select from '@/components/common/Select.vue'
import ProfitAnalysisView from '../ProfitAnalysisView.vue'

const { getProfitAnalysis, createProfitAdjustment, getGroups, listAccounts, searchUsers, showError } = vi.hoisted(() => ({
  getProfitAnalysis: vi.fn(),
  createProfitAdjustment: vi.fn(),
  getGroups: vi.fn(),
  listAccounts: vi.fn(),
  searchUsers: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin/profit', () => ({ adminProfitAPI: { getProfitAnalysis, createProfitAdjustment } }))
vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: { getAllIncludingInactive: getGroups },
    accounts: { list: listAccounts },
    usage: { searchUsers }
  }
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError }) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } })
}))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-chartjs', () => ({
  Line: { name: 'Line', props: ['data', 'options'], template: '<div data-test="trend" />' }
}))

const dateRangeStub = {
  name: 'DateRangePicker',
  props: ['startDate', 'endDate'],
  emits: ['update:startDate', 'update:endDate', 'change'],
  template: '<div data-test="date-range" />'
}
const wrappers: VueWrapper[] = []

function sourceReport(): ProfitAnalysisReport {
  const metrics = { requests: 10, revenue: 1000, estimated_cost: 350, profit: 650, margin: 0.65, cost_coverage: 1, image_count: 2 }
  return {
    summary: { ...metrics, profit: 630, margin: 0.63, unpriced_image_requests: 0, unpriced_image_revenue: 0, manual_adjustment: -20 },
    daily: [
      { date: '2026-12-01', revenue: 400, estimated_cost: 140, profit: 240, manual_adjustment: -20 },
      { date: '2026-12-02', revenue: 600, estimated_cost: 210, profit: 390, manual_adjustment: 0 }
    ],
    accounts: [{ ...metrics, account_id: 21, account_name: 'Source account' }],
    users: [{ ...metrics, user_id: 11, email: 'customer@example.test' }],
    groups: [{ ...metrics, group_id: 31, group_name: '香蕉生图' }],
    models: [{ ...metrics, model: 'sample-model' }],
    adjustments: [{ id: 1, date: '2026-12-01', amount: -20, note: 'INTERNAL REBATE', created_at: '2026-12-01T12:00:00Z' }]
  }
}

async function mountView() {
  const wrapper = mount(ProfitAnalysisView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        DateRangePicker: dateRangeStub,
        Icon: true,
        LoadingSpinner: true,
        teleport: true
      }
    }
  })
  wrappers.push(wrapper)
  await flushPromises()
  wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-02' })
  await flushPromises()
  return wrapper
}

function amount(wrapper: VueWrapper, name: string): number {
  return Number(wrapper.get(`[data-test="${name}"]`).text().replace(/[^0-9.\-]/g, ''))
}

async function multiplierMode(wrapper: VueWrapper, value = '0.6') {
  await wrapper.get('[data-test="profit-cost-mode"]').setValue('multiplier')
  await wrapper.get('[data-test="profit-cost-multiplier"]').setValue(value)
  await flushPromises()
}

function chartValues(wrapper: VueWrapper): number[][] {
  return wrapper.findComponent({ name: 'Line' }).props('data').datasets.map((dataset: { data: number[] }) => dataset.data)
}

function button(wrapper: VueWrapper, key: string) {
  const result = wrapper.findAll('button').find(item => item.text() === key)
  if (!result) throw new Error(`Missing button ${key}`)
  return result
}

async function chooseGroup(wrapper: VueWrapper, label: string) {
  const select = wrapper.findAllComponents(Select)[0]!
  await select.get('button.select-trigger').trigger('click')
  const option = select.findAll('[role="option"]').find(item => item.text() === label)
  if (!option) throw new Error(`Missing group ${label}`)
  await option.trigger('click')
  await flushPromises()
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(done => { resolve = done })
  return { promise, resolve }
}

beforeEach(() => {
  getGroups.mockReset().mockResolvedValue([{ id: 31, name: '香蕉生图' }, { id: 32, name: 'Other group' }])
  getProfitAnalysis.mockReset().mockImplementation(async () => sourceReport())
  createProfitAdjustment.mockReset().mockResolvedValue({ id: 2, date: '2026-12-01', amount: -20, note: '', created_at: '2026-12-01T12:00:00Z' })
  listAccounts.mockReset().mockResolvedValue({ items: [{ id: 21, name: 'Source account' }] })
  searchUsers.mockReset().mockResolvedValue([{ id: 11, email: 'customer@example.test', deleted: false }])
  showError.mockReset()
})

afterEach(() => {
  for (const wrapper of wrappers.splice(0)) wrapper.unmount()
  vi.restoreAllMocks()
})

describe('ProfitAnalysisView multiplier calculations', () => {
  it('retains the system report and existing adjustment form by default', async () => {
    const wrapper = await mountView()
    expect(wrapper.get<HTMLSelectElement>('[data-test="profit-cost-mode"]').element.value).toBe('system')
    expect(amount(wrapper, 'profit-revenue')).toBe(1000)
    expect(amount(wrapper, 'profit-cost')).toBe(350)
    expect(amount(wrapper, 'profit-value')).toBe(630)
    expect(wrapper.find('[data-test="adjustment-form"]').exists()).toBe(true)
    expect(chartValues(wrapper)).toEqual([[400, 600], [140, 210], [240, 390]])
  })

  it('calculates from actual consumption without extra API calls or global rebates', async () => {
    const wrapper = await mountView()
    const reads = getProfitAnalysis.mock.calls.length
    await multiplierMode(wrapper)
    expect(amount(wrapper, 'profit-revenue')).toBe(1000)
    expect(amount(wrapper, 'profit-cost')).toBe(600)
    expect(amount(wrapper, 'profit-value')).toBe(400)
    expect(amount(wrapper, 'profit-margin')).toBe(40)
    expect(chartValues(wrapper)).toEqual([[400, 600], [240, 360], [160, 240]])
    expect(getProfitAnalysis).toHaveBeenCalledTimes(reads)
    expect(createProfitAdjustment).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="profit-summary"]').text()).not.toContain('INTERNAL REBATE')
  })

  it.each([
    ['admin.profitAnalysis.accountTab', 'Source account'],
    ['admin.profitAnalysis.customerTab', 'customer@example.test'],
    ['admin.profitAnalysis.groupTab', '香蕉生图'],
    ['admin.profitAnalysis.modelTab', 'sample-model']
  ])('keeps the %s ranking in the same multiplier context', async (tab, name) => {
    const wrapper = await mountView()
    await multiplierMode(wrapper)
    await button(wrapper, tab).trigger('click')
    const text = wrapper.get('tbody').text()
    expect(text).toContain(name)
    expect(text).toContain('$600.0000')
    expect(text).toContain('$400.0000')
    expect(text).not.toContain('$350.0000')
  })

  it('switches back to the untouched system costs, adjustment and chart', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper)
    await wrapper.get('[data-test="profit-cost-mode"]').setValue('system')
    expect(amount(wrapper, 'profit-cost')).toBe(350)
    expect(amount(wrapper, 'profit-value')).toBe(630)
    expect(chartValues(wrapper)).toEqual([[400, 600], [140, 210], [240, 390]])
    expect(createProfitAdjustment).not.toHaveBeenCalled()
  })

  it.each(['', '-0.1', 'NaN', 'Infinity', '0.1234567'])('does not substitute old system amounts for invalid rate %j', async rate => {
    const wrapper = await mountView()
    await multiplierMode(wrapper, rate)
    expect(wrapper.get('[data-test="profit-cost"]').text()).toBe('—')
    expect(wrapper.get('[data-test="profit-value"]').text()).toBe('—')
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="trend"]').exists()).toBe(false)
    expect(createProfitAdjustment).not.toHaveBeenCalled()
  })

  it.each([
    ['0', 0, 1000, 100],
    ['1.2', 1200, -200, -20]
  ])('accepts rate %s including zero costs and a loss', async (rate, cost, profit, margin) => {
    const wrapper = await mountView()
    await multiplierMode(wrapper, String(rate))
    expect(amount(wrapper, 'profit-cost')).toBe(cost)
    expect(amount(wrapper, 'profit-value')).toBe(profit)
    expect(amount(wrapper, 'profit-margin')).toBe(margin)
  })

  it('sums each daily segment and does not fabricate time-sliced rankings', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper)
    await wrapper.get('[data-test="profit-segmented"]').setValue(true)
    let row = wrapper.get('[data-test="profit-rate-row"]')
    await row.get('[data-test="rate-start"]').setValue('2026-12-01')
    await row.get('[data-test="rate-end"]').setValue('2026-12-01')
    await row.get('[data-test="rate-multiplier"]').setValue('0.5')
    await wrapper.get('[data-test="add-profit-rate"]').trigger('click')
    row = wrapper.findAll('[data-test="profit-rate-row"]')[1]!
    await row.get('[data-test="rate-start"]').setValue('2026-12-02')
    await row.get('[data-test="rate-end"]').setValue('2026-12-02')
    await row.get('[data-test="rate-multiplier"]').setValue('0.8')
    await flushPromises()
    expect(amount(wrapper, 'profit-cost')).toBe(680)
    expect(amount(wrapper, 'profit-value')).toBe(320)
    expect(chartValues(wrapper)).toEqual([[400, 600], [200, 480], [200, 120]])
    expect(wrapper.findAll('tbody tr').some(item => item.text().includes('Source account'))).toBe(false)
    expect(wrapper.get('tbody').text()).toContain('admin.profitAnalysis.segmentedRankingUnavailable')
    expect(wrapper.text()).not.toContain('$350.0000')
    expect(createProfitAdjustment).not.toHaveBeenCalled()
  })

  it('resets segmented dates when the date range changes instead of reusing a stale period', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper)
    await wrapper.get('[data-test="profit-segmented"]').setValue(true)
    await wrapper.get('[data-test="add-profit-rate"]').trigger('click')
    const january = sourceReport()
    january.daily = january.daily.map((point, index) => ({ ...point, date: `2027-01-0${index + 1}` }))
    getProfitAnalysis.mockResolvedValueOnce(january)
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2027-01-01', endDate: '2027-01-02' })
    await flushPromises()
    expect(wrapper.findAll('[data-test="profit-rate-row"]')).toHaveLength(1)
    const row = wrapper.get('[data-test="profit-rate-row"]')
    expect(row.get<HTMLInputElement>('[data-test="rate-start"]').element.value).toBe('2027-01-01')
    expect(row.get<HTMLInputElement>('[data-test="rate-end"]').element.value).toBe('2027-01-02')
  })

  it('hides previous multiplier amounts if multiplier mode is reopened while the next group report is loading', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper)
    const next = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(next.promise)
    await chooseGroup(wrapper, 'Other group')
    await multiplierMode(wrapper)
    expect(wrapper.get('[data-test="profit-cost"]').text()).toBe('—')
    expect(wrapper.get('[data-test="profit-value"]').text()).toBe('—')
    next.resolve(sourceReport())
    await flushPromises()
    expect(amount(wrapper, 'profit-cost')).toBe(600)
  })

  it('does not show prior multiplier totals after a failed filtered request', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper)
    getProfitAnalysis.mockRejectedValueOnce({ message: 'Group failed', status: 500 })
    await chooseGroup(wrapper, 'Other group')
    await multiplierMode(wrapper)
    expect(wrapper.get('[data-test="profit-cost"]').text()).toBe('—')
    expect(wrapper.get('[data-test="profit-value"]').text()).toBe('—')
    expect(showError).toHaveBeenCalledWith('Group failed')
  })

  it('clears the old multiplier and returns to system mode when the customer context changes', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper, '0.8')
    expect(amount(wrapper, 'profit-cost')).toBe(800)
    await chooseGroup(wrapper, 'Other group')
    expect(wrapper.get<HTMLSelectElement>('[data-test="profit-cost-mode"]').element.value).toBe('system')
    expect(wrapper.get<HTMLInputElement>('[data-test="profit-cost-multiplier"]').element.value).toBe('')
    await wrapper.get('[data-test="profit-cost-mode"]').setValue('multiplier')
    expect(wrapper.get('[data-test="profit-cost"]').text()).toBe('—')
    expect(wrapper.get('[data-test="profit-value"]').text()).toBe('—')
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.profitAnalysis.invalidCostMultiplier')
  })

  it('does not apply an unsubmitted model filter to the previously loaded report', async () => {
    const wrapper = await mountView()
    await multiplierMode(wrapper, '0.8')
    const reads = getProfitAnalysis.mock.calls.length
    const model = wrapper.get('input[list="profit-analysis-models"]')
    await model.setValue('new-model')
    await multiplierMode(wrapper)
    expect(getProfitAnalysis).toHaveBeenCalledTimes(reads)
    expect(wrapper.get('[data-test="profit-cost"]').text()).toBe('—')
    expect(wrapper.get('[data-test="profit-value"]').text()).toBe('—')
    await model.trigger('keyup', { key: 'Enter' })
    await flushPromises()
    expect(getProfitAnalysis).toHaveBeenCalledTimes(reads + 1)
    expect(getProfitAnalysis.mock.calls.at(-1)![0]).toMatchObject({ model: 'new-model' })
    expect(amount(wrapper, 'profit-cost')).toBe(600)
    expect(amount(wrapper, 'profit-value')).toBe(400)
    expect(createProfitAdjustment).not.toHaveBeenCalled()
  })

  it('preserves the existing selected image-cost rule when returning to system mode', async () => {
    const wrapper = await mountView()
    expect(getProfitAnalysis.mock.calls[0]![0]).toMatchObject({ image_group_id: 31, image_cost_per_image: 0.06 })
    await multiplierMode(wrapper)
    await wrapper.get('[data-test="profit-cost-mode"]').setValue('system')
    await button(wrapper, 'admin.profitAnalysis.refresh').trigger('click')
    await flushPromises()
    const filters = getProfitAnalysis.mock.calls.at(-1)![0] as ProfitAnalysisFilters
    expect(filters.image_group_id).toBe(31)
    expect(filters.image_cost_per_image).toBe(0.06)
    expect(createProfitAdjustment).not.toHaveBeenCalled()
  })
})
