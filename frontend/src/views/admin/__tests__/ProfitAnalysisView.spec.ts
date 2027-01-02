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
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } })
}))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/profit/ProfitPageNav.vue', () => ({ default: { template: '<nav data-test="profit-page-nav" />' } }))
vi.mock('vue-chartjs', () => ({
  Line: { name: 'Line', props: ['data', 'options'], template: '<div data-test="trend" />' }
}))

const wrappers: VueWrapper[] = []
const dateRangeStub = {
  name: 'DateRangePicker',
  props: ['startDate', 'endDate'],
  emits: ['update:startDate', 'update:endDate', 'change'],
  template: '<div data-test="date-range" />'
}

function mountView() {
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
  return wrapper
}

function report(overrides: Partial<ProfitAnalysisReport['summary']> = {}): ProfitAnalysisReport {
  const metrics = { requests: 3, revenue: 10, estimated_cost: 6, profit: 4, margin: 0.4, cost_coverage: 1, image_count: 2 }
  return {
    summary: { ...metrics, unpriced_image_requests: 0, unpriced_image_revenue: 0, manual_adjustment: 0, ...overrides },
    daily: [{ date: '2026-12-01', revenue: 10, estimated_cost: 6, profit: 4, manual_adjustment: 0 }],
    accounts: [{ ...metrics, account_id: 21, account_name: 'Banana account' }],
    users: [{ ...metrics, user_id: 11, email: 'customer@example.test' }],
    groups: [{ ...metrics, group_id: 31, group_name: 'Banana group' }],
    models: [{ ...metrics, model: 'banana-image' }],
    adjustments: []
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: unknown) => void
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise
    reject = rejectPromise
  })
  return { promise, resolve, reject }
}

function lastFilters(): ProfitAnalysisFilters {
  return getProfitAnalysis.mock.calls.at(-1)![0]
}

function button(wrapper: VueWrapper, key: string) {
  const found = wrapper.findAll('button').find(item => item.text() === key)
  if (!found) throw new Error(`Missing button: ${key}`)
  return found
}

async function choose(wrapper: VueWrapper, selectIndex: number, label: string) {
  const select = wrapper.findAllComponents(Select)[selectIndex]!
  await select.get('button.select-trigger').trigger('click')
  const option = select.findAll('[role="option"]').find(item => item.text() === label)
  if (!option) throw new Error(`Missing option: ${label}`)
  await option.trigger('click')
  await flushPromises()
}

function metricValue(wrapper: VueWrapper, label: string) {
  const card = wrapper.findAll('.card').find(item => item.findAll('p').some(p => p.text() === label))
  if (!card) throw new Error(`Missing metric: ${label}`)
  return card.findAll('p')[1]!.text()
}

beforeEach(() => {
  getGroups.mockReset().mockResolvedValue([{ id: 31, name: '香蕉3生图' }, { id: 32, name: 'Other group' }])
  getProfitAnalysis.mockReset().mockResolvedValue(report())
  createProfitAdjustment.mockReset().mockImplementation(async (input) => ({ ...input, id: 1, created_at: '2026-12-01T12:00:00Z' }))
  listAccounts.mockReset().mockResolvedValue({ items: [{ id: 21, name: 'Banana account' }] })
  searchUsers.mockReset().mockResolvedValue([{ id: 11, email: 'customer@example.test', deleted: false }])
  showError.mockReset()
})

afterEach(() => {
  for (const wrapper of wrappers.splice(0)) wrapper.unmount()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('ProfitAnalysisView mounted interactions', () => {
  it('cancels decimal adjustments to strict zero profit and trend when reads remain stale', async () => {
    const empty = report({ requests: 0, revenue: 0, estimated_cost: 0, profit: 0, margin: 0 })
    empty.daily[0] = { date: '2026-12-01', revenue: 0, estimated_cost: 0, profit: 0, manual_adjustment: 0 }
    getProfitAnalysis.mockResolvedValue(empty)
    let adjustmentID = 0
    createProfitAdjustment.mockImplementation(async (input) => ({ ...input, id: ++adjustmentID, created_at: '2026-12-01T12:00:00Z' }))
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-01' })
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    for (const [direction, amount] of [['increase', '0.1'], ['increase', '0.2'], ['decrease', '0.3']]) {
      await wrapper.get('#profit-adjustment-direction').setValue(direction)
      await wrapper.get('#profit-adjustment-amount').setValue(amount)
      await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
      await flushPromises()
    }

    const state = wrapper.vm.$ as unknown as { setupState: { report: ProfitAnalysisReport } }
    expect(state.setupState.report.summary.profit).toBe(0)
    expect(state.setupState.report.daily[0]!.profit).toBe(0)
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$0.0000')
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([0])
    expect(createProfitAdjustment).toHaveBeenCalledTimes(3)
  })

  it('excludes unpriced revenue from the immediate margin and inserts sorted adjustment-only days without changing rankings', async () => {
    const original = report({ revenue: 15, unpriced_image_revenue: 5, unpriced_image_requests: 1 })
    original.daily = [
      { date: '2026-12-03', revenue: 0, estimated_cost: 0, profit: 0, manual_adjustment: 0 },
      { date: '2026-12-01', revenue: 15, estimated_cost: 6, profit: 4, manual_adjustment: 0 }
    ]
    getProfitAnalysis.mockResolvedValue(original)
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-03' })
    await flushPromises()
    const ranking = wrapper.get('tbody tr').text()
    const refresh = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(refresh.promise)
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-02')
    await wrapper.get('#profit-adjustment-amount').setValue('2')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()

    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$6.0000')
    expect(metricValue(wrapper, 'admin.profitAnalysis.margin')).toBe('60.00%')
    const chart = wrapper.findComponent({ name: 'Line' }).props('data')
    expect(chart.labels).toEqual(['2026-12-01', '2026-12-02', '2026-12-03'])
    expect(chart.datasets.map((dataset: { data: number[] }) => dataset.data)).toEqual([[15, 0, 0], [6, 0, 0], [4, 2, 0]])
    expect(wrapper.get('tbody tr').text()).toBe(ranking)
    refresh.resolve(original)
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.margin')).toBe('60.00%')
    expect(wrapper.get('tbody tr').text()).toBe(ranking)
  })

  it('clears a confirmed global report when a later entity-filtered refresh fails', async () => {
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-01' })
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    await wrapper.get('#profit-adjustment-amount').setValue('2')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$6.0000')

    getProfitAnalysis.mockRejectedValueOnce({ message: 'Filtered read failed' })
    await choose(wrapper, 0, 'Other group')
    expect(lastFilters().group_id).toBe(32)
    expect(showError).toHaveBeenCalledWith('Filtered read failed')
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('—')
    expect(wrapper.find('[data-test="profit-load-error"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="trend"]').exists()).toBe(false)
    expect(wrapper.get('tbody').text()).not.toContain('Banana account')
    expect(wrapper.find('[data-test="adjustment-history"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="adjustment-saved"]').exists()).toBe(true)
  })

  it('hides a previous-scope trend while a changed date range is still loading', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-test="trend"]').exists()).toBe(true)
    const refresh = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(refresh.promise)
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-02', endDate: '2026-12-02' })
    await flushPromises()
    expect(wrapper.find('[data-test="trend"]').exists()).toBe(false)

    const scoped = report()
    scoped.daily[0] = { ...scoped.daily[0]!, date: '2026-12-02' }
    refresh.resolve(scoped)
    await flushPromises()
    expect(wrapper.findComponent({ name: 'Line' }).props('data').labels).toEqual(['2026-12-02'])
  })

  it.each([
    ['increase', 2.125, 6.125],
    ['decrease', -2.125, 1.875]
  ])('immediately applies a confirmed %s adjustment while refresh is pending and reconciles stale snapshots without double counting', async (direction, amount, profit) => {
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-01' })
    await flushPromises()
    const currentFilters = { ...lastFilters() }
    const refresh = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(refresh.promise)
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    await wrapper.get('#profit-adjustment-direction').setValue(direction)
    await wrapper.get('#profit-adjustment-amount').setValue('2.125')
    await wrapper.get('#profit-adjustment-note').setValue('Confirmed adjustment')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()

    expect(createProfitAdjustment).toHaveBeenCalledTimes(1)
    expect(lastFilters()).toEqual(currentFilters)
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe(`$${Number(profit).toFixed(4)}`)
    expect(metricValue(wrapper, 'admin.profitAnalysis.margin')).toBe(`${(Number(profit) * 10).toFixed(2)}%`)
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([profit])
    expect(wrapper.get('[data-test="adjustment-total"]').text()).toContain(`${Number(amount) < 0 ? '-' : '+'}$2.1250`)
    expect(wrapper.get('[data-test="adjustment-history"]').findAll('li')).toHaveLength(1)
    expect(wrapper.get('[data-test="adjustment-history"]').text()).toContain('Confirmed adjustment')
    expect(wrapper.get('[data-test="adjustment-saved"]').exists()).toBe(true)

    refresh.resolve(report())
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe(`$${Number(profit).toFixed(4)}`)
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([profit])
    expect(wrapper.get('[data-test="adjustment-history"]').findAll('li')).toHaveLength(1)

    const updated = report({ profit: Number(profit), margin: Number(profit) / 10, manual_adjustment: Number(amount) })
    updated.daily[0] = { ...updated.daily[0]!, profit: Number(profit), manual_adjustment: Number(amount) }
    updated.adjustments = [{ id: 1, date: '2026-12-01', amount: Number(amount), note: 'Confirmed adjustment', created_at: '2026-12-01T12:00:00Z' }]
    getProfitAnalysis.mockResolvedValueOnce(updated)
    await button(wrapper, 'admin.profitAnalysis.refresh').trigger('click')
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe(`$${Number(profit).toFixed(4)}`)
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([profit])
    expect(wrapper.get('[data-test="adjustment-history"]').findAll('li')).toHaveLength(1)
    expect(createProfitAdjustment).toHaveBeenCalledTimes(1)
    expect(showError).not.toHaveBeenCalled()
  })

  it('retains confirmed totals, trend and history when the post-save report refresh fails', async () => {
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-01' })
    await flushPromises()
    getProfitAnalysis.mockRejectedValueOnce({ message: 'Read failed after save' })
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    await wrapper.get('#profit-adjustment-amount').setValue('1.25')
    await wrapper.get('#profit-adjustment-note').setValue('Saved despite refresh failure')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('Read failed after save')
    expect(createProfitAdjustment).toHaveBeenCalledTimes(1)
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$5.2500')
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([5.25])
    expect(wrapper.get('[data-test="adjustment-history"]').text()).toContain('Saved despite refresh failure')
    expect(wrapper.get('[data-test="adjustment-saved"]').exists()).toBe(true)
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-amount').element.value).toBe('')
  })

  it.each(['entity filter', 'date range'])('does not merge a global adjustment into a different %s selected while saving', async (scopeChange) => {
    const save = deferred<{ id: number; date: string; amount: number; note: string; created_at: string }>()
    createProfitAdjustment.mockReturnValueOnce(save.promise)
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-01' })
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    await wrapper.get('#profit-adjustment-amount').setValue('2')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()

    const scoped = report({ profit: 12, margin: 1.2 })
    scoped.daily[0] = { ...scoped.daily[0]!, date: scopeChange === 'date range' ? '2026-12-02' : '2026-12-01', profit: 12 }
    getProfitAnalysis.mockResolvedValueOnce(scoped)
    if (scopeChange === 'entity filter') {
      await choose(wrapper, 0, 'Other group')
    } else {
      wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-02', endDate: '2026-12-02' })
      await flushPromises()
    }
    const refresh = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(refresh.promise)
    save.resolve({ id: 1, date: '2026-12-01', amount: 2, note: '', created_at: '2026-12-01T12:00:00Z' })
    await flushPromises()

    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$12.0000')
    expect(wrapper.find('[data-test="adjustment-history"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="adjustment-saved"]').exists()).toBe(true)
    if (scopeChange === 'entity filter') expect(lastFilters().group_id).toBe(32)
    else expect(lastFilters()).toEqual(expect.objectContaining({ start_date: '2026-12-02', end_date: '2026-12-02' }))

    refresh.resolve(scoped)
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$12.0000')
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([12])
    expect(wrapper.find('[data-test="adjustment-history"]').exists()).toBe(false)
  })

  it('reconciles consecutive six-decimal adjustments exactly when reads remain stale', async () => {
    let adjustmentID = 0
    createProfitAdjustment.mockImplementation(async (input) => ({ ...input, id: ++adjustmentID, created_at: '2026-12-01T12:00:00Z' }))
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-01', endDate: '2026-12-01' })
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    for (const [direction, amount] of [['increase', '0.100001'], ['increase', '0.200002'], ['decrease', '0.300003']]) {
      await wrapper.get('#profit-adjustment-direction').setValue(direction)
      await wrapper.get('#profit-adjustment-amount').setValue(amount)
      await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
      await flushPromises()
    }

    expect(createProfitAdjustment).toHaveBeenCalledTimes(3)
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$4.0000')
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([4])
    expect(wrapper.get('[data-test="adjustment-total"]').text()).toContain('$0.0000')
    expect(wrapper.get('[data-test="adjustment-history"]').findAll('li')).toHaveLength(3)
    expect(showError).not.toHaveBeenCalled()
  })

  it.each([
    ['increase', 2.125, 6.125],
    ['decrease', -2.125, 1.875]
  ])('saves a dated %s adjustment and reloads total profit and trend', async (direction, amount, profit) => {
    const updated = report({ profit: Number(profit), margin: Number(profit) / 10, manual_adjustment: Number(amount) })
    updated.daily[0] = { ...updated.daily[0]!, profit: Number(profit), manual_adjustment: Number(amount) }
    updated.adjustments = [{ id: 1, date: '2026-12-01', amount: Number(amount), note: 'Extra expense', created_at: '2026-12-01T12:00:00Z' }]
    getProfitAnalysis.mockResolvedValueOnce(report()).mockResolvedValueOnce(updated)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('2026-12-01')
    await wrapper.get('#profit-adjustment-direction').setValue(direction)
    await wrapper.get('#profit-adjustment-amount').setValue('2.125')
    await wrapper.get('#profit-adjustment-note').setValue('  Extra expense  ')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()
    expect(createProfitAdjustment).toHaveBeenCalledTimes(1)
    expect(createProfitAdjustment).toHaveBeenCalledWith({ date: '2026-12-01', amount, note: 'Extra expense' })
    expect(getProfitAnalysis).toHaveBeenCalledTimes(2)
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe(`$${Number(profit).toFixed(4)}`)
    expect(wrapper.findComponent({ name: 'Line' }).props('data').datasets[2].data).toEqual([profit])
    expect(wrapper.get('[data-test="adjustment-history"]').text()).toContain('Extra expense')
    expect(wrapper.get('[data-test="adjustment-saved"]').text()).toContain('2026-12-01')
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-amount').element.value).toBe('')
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-note').element.value).toBe('')
    expect(showError).not.toHaveBeenCalled()
  })

  it('disables saving and prevents duplicate writes while an adjustment is in flight', async () => {
    const save = deferred<{ id: number; date: string; amount: number; note: string; created_at: string }>()
    createProfitAdjustment.mockReturnValueOnce(save.promise)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-amount').setValue('1')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    expect(createProfitAdjustment).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-test="save-adjustment"]').attributes('disabled')).toBeDefined()
    save.resolve({ id: 1, date: '2026-12-01', amount: 1, note: '', created_at: '2026-12-01T12:00:00Z' })
    await flushPromises()
    expect(wrapper.get('[data-test="save-adjustment"]').attributes('disabled')).toBeUndefined()
  })

  it('keeps the date and amount after a failed adjustment and permits retry', async () => {
    createProfitAdjustment.mockRejectedValueOnce({ message: 'Write failed' })
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('2000-01-01')
    await wrapper.get('#profit-adjustment-amount').setValue('1.5')
    await wrapper.get('#profit-adjustment-note').setValue('Keep me')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('Write failed')
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-date').element.value).toBe('2000-01-01')
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-amount').element.value).toBe('1.5')
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-note').element.value).toBe('Keep me')
    expect(getProfitAnalysis).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()
    expect(createProfitAdjustment).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-test="adjustment-outside-range"]').text()).toContain('admin.profitAnalysis.adjustmentOutsideRange')
  })

  it('keeps the saved confirmation if report refresh fails so the write is not repeated', async () => {
    getProfitAnalysis.mockResolvedValueOnce(report()).mockRejectedValueOnce({ message: 'Read failed' }).mockResolvedValueOnce(report())
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-amount').setValue('1')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('Read failed')
    expect(wrapper.get('[data-test="adjustment-saved"]').exists()).toBe(true)
    expect(wrapper.get<HTMLInputElement>('#profit-adjustment-amount').element.value).toBe('')
    await button(wrapper, 'admin.profitAnalysis.refresh').trigger('click')
    await flushPromises()
    expect(createProfitAdjustment).toHaveBeenCalledTimes(1)
    expect(getProfitAnalysis).toHaveBeenCalledTimes(3)
  })

  it.each(['', '0', '-1', '0.0000001', '1.1234567', '1000000001'])('rejects invalid adjustment amount %j', async (amount) => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-amount').setValue(amount)
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    expect(createProfitAdjustment).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.profitAnalysis.invalidAdjustmentAmount')
  })

  it('rejects an empty date and does not write an adjustment', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-date').setValue('')
    await wrapper.get('#profit-adjustment-amount').setValue('1')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    expect(createProfitAdjustment).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.profitAnalysis.invalidAdjustmentDate')
  })

  it('accepts six-decimal adjustments without rounding them to display precision', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-amount').setValue('0.000001')
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    await flushPromises()
    expect(createProfitAdjustment).toHaveBeenCalledWith(expect.objectContaining({ amount: 0.000001 }))
    expect(wrapper.get('[data-test="adjustment-saved"]').text()).toContain('+$0.000001')
  })

  it('rejects notes longer than the server limit', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#profit-adjustment-amount').setValue('1')
    await wrapper.get('#profit-adjustment-note').setValue('x'.repeat(501))
    await wrapper.get('[data-test="adjustment-form"]').trigger('submit')
    expect(createProfitAdjustment).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.profitAnalysis.invalidAdjustmentNote')
  })

  it('explains that entity-filtered reports exclude global adjustments, including balance billing type zero', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-test="adjustment-filtered"]').exists()).toBe(false)
    await choose(wrapper, 1, 'admin.profitAnalysis.balance')
    expect(wrapper.get('[data-test="adjustment-filtered"]').text()).toContain('admin.profitAnalysis.adjustmentFiltered')
    await button(wrapper, 'admin.profitAnalysis.clearFilters').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="adjustment-filtered"]').exists()).toBe(false)
  })

  it('waits for groups and sends the fractional default image price as a number', async () => {
    const groups = deferred<Array<{ id: number; name: string }>>()
    getGroups.mockReturnValueOnce(groups.promise)
    const wrapper = mountView()
    await flushPromises()
    expect(getProfitAnalysis).not.toHaveBeenCalled()
    groups.resolve([{ id: 31, name: '香蕉3生图' }])
    await flushPromises()

    expect(getProfitAnalysis).toHaveBeenCalledTimes(1)
    expect(lastFilters()).toEqual(expect.objectContaining({ image_group_id: 31, image_cost_per_image: 0.06 }))
    expect(lastFilters().timezone).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone)
    const end = new Date()
    const start = new Date(end)
    start.setDate(start.getDate() - 29)
    const localDate = (date: Date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
    expect(lastFilters()).toEqual(expect.objectContaining({ start_date: localDate(start), end_date: localDate(end) }))
    expect(wrapper.get<HTMLInputElement>('input[type="checkbox"]').element.checked).toBe(true)
    expect(metricValue(wrapper, 'admin.profitAnalysis.margin')).toBe('40.00%')
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$4.0000')
  })

  it('loads without a manual image rule when no Banana group exists', async () => {
    getGroups.mockResolvedValueOnce([{ id: 32, name: 'Other group' }])
    const wrapper = mountView()
    await flushPromises()
    expect(lastFilters()).not.toHaveProperty('image_cost_per_image')
    expect(lastFilters()).not.toHaveProperty('image_group_id')
    expect(wrapper.get('input[type="number"]').attributes('disabled')).toBeDefined()
  })

  it('still requests the report when the optional group lookup fails', async () => {
    getGroups.mockRejectedValueOnce(new Error('groups unavailable'))
    mountView()
    await flushPromises()
    expect(getProfitAnalysis).toHaveBeenCalledTimes(1)
    expect(lastFilters()).not.toHaveProperty('image_cost_per_image')
    expect(showError).not.toHaveBeenCalled()
  })

  it('disables and reenables the manual rule without losing the selected group', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('input[type="checkbox"]').setValue(false)
    await flushPromises()
    expect(lastFilters()).not.toHaveProperty('image_cost_per_image')
    expect(lastFilters()).not.toHaveProperty('image_group_id')
    expect(wrapper.findAllComponents(Select)[2]!.props('disabled')).toBe(true)
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await flushPromises()
    expect(lastFilters()).toEqual(expect.objectContaining({ image_group_id: 31, image_cost_per_image: 0.06 }))
  })

  it('submits edited fractional prices and a different image group through real controls', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('input[type="number"]').setValue('0.125')
    await flushPromises()
    expect(lastFilters().image_cost_per_image).toBe(0.125)
    expect(typeof lastFilters().image_cost_per_image).toBe('number')
    await choose(wrapper, 2, 'Other group')
    expect(lastFilters()).toEqual(expect.objectContaining({ image_group_id: 32, image_cost_per_image: 0.125 }))
    await choose(wrapper, 2, 'admin.profitAnalysis.selectImageGroup')
    expect(lastFilters()).not.toHaveProperty('image_cost_per_image')
  })

  it.each(['0', '-0.01', ''])('omits the manual rule for nonpositive or empty price %j', async (price) => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('input[type="number"]').setValue(price)
    await flushPromises()
    expect(lastFilters()).not.toHaveProperty('image_cost_per_image')
    expect(lastFilters()).not.toHaveProperty('image_group_id')
  })

  it('preserves the numeric zero billing type and combines group and trimmed model filters', async () => {
    const wrapper = mountView()
    await flushPromises()
    await choose(wrapper, 0, 'Other group')
    await choose(wrapper, 1, 'admin.profitAnalysis.balance')
    await wrapper.get('input[list="profit-analysis-models"]').setValue('  banana-image  ')
    await wrapper.get('input[list="profit-analysis-models"]').trigger('keyup', { key: 'Enter' })
    await flushPromises()
    expect(lastFilters()).toEqual(expect.objectContaining({ group_id: 32, billing_type: 0, model: 'banana-image' }))
    await choose(wrapper, 1, 'admin.profitAnalysis.subscription')
    expect(lastFilters().billing_type).toBe(1)
  })

  it('searches and selects accounts and users, then clears ordinary filters', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const wrapper = mountView()
    await flushPromises()
    const account = wrapper.get('input[placeholder="admin.profitAnalysis.searchAccount"]')
    await account.setValue('Banana')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(1, 30, { search: 'Banana', lite: 'true' })
    await button(wrapper, 'Banana account#21').trigger('click')
    await flushPromises()
    expect(lastFilters().account_id).toBe(21)
    const user = wrapper.get('input[placeholder="admin.profitAnalysis.searchCustomer"]')
    await user.setValue('customer')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(searchUsers).toHaveBeenLastCalledWith('customer')
    await button(wrapper, 'customer@example.test').trigger('click')
    await flushPromises()
    expect(lastFilters()).toEqual(expect.objectContaining({ account_id: 21, user_id: 11 }))
    await choose(wrapper, 0, 'Other group')
    await choose(wrapper, 1, 'admin.profitAnalysis.balance')
    await wrapper.get('input[list="profit-analysis-models"]').setValue('banana-image')
    await button(wrapper, 'admin.profitAnalysis.clearFilters').trigger('click')
    await flushPromises()
    expect(lastFilters()).toEqual(expect.objectContaining({
      account_id: undefined, user_id: undefined, group_id: undefined, billing_type: undefined, model: undefined,
      image_group_id: 31, image_cost_per_image: 0.06
    }))
    expect(account.element).toHaveProperty('value', '')
    expect(user.element).toHaveProperty('value', '')
  })

  it('applies changed dates and keeps chart and ranking values in sync with the report', async () => {
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-11-01', endDate: '2026-11-30' })
    await flushPromises()
    expect(lastFilters()).toEqual(expect.objectContaining({ start_date: '2026-11-01', end_date: '2026-11-30' }))
    expect(wrapper.text()).toContain('2026-11-01 — 2026-11-30')
    const chart = wrapper.findComponent({ name: 'Line' })
    expect(chart.props('data').datasets.map((dataset: { data: number[] }) => dataset.data)).toEqual([[10], [6], [4]])
    expect(wrapper.get('tbody').text()).toContain('40.00%')
    expect(wrapper.get('tbody').text()).toContain('100.00%')
  })

  it.each([
    ['admin.profitAnalysis.accountTab', 'account_id', 21],
    ['admin.profitAnalysis.customerTab', 'user_id', 11],
    ['admin.profitAnalysis.groupTab', 'group_id', 31],
    ['admin.profitAnalysis.modelTab', 'model', 'banana-image']
  ])('drills down from the %s ranking', async (tab, filter, expected) => {
    const wrapper = mountView()
    await flushPromises()
    await button(wrapper, String(tab)).trigger('click')
    await wrapper.get('tbody tr').trigger('click')
    await flushPromises()
    expect(lastFilters()).toHaveProperty(String(filter), expected)
  })

  it('aborts an earlier report and ignores its late response', async () => {
    const first = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(first.promise).mockResolvedValueOnce(report({ revenue: 20 }))
    const wrapper = mountView()
    await flushPromises()
    const firstSignal = getProfitAnalysis.mock.calls[0]![1].signal as AbortSignal
    expect(firstSignal.aborted).toBe(false)
    expect(button(wrapper, 'admin.profitAnalysis.refresh').attributes('disabled')).toBeDefined()
    await choose(wrapper, 0, 'Other group')
    expect(firstSignal.aborted).toBe(true)
    expect(metricValue(wrapper, 'admin.profitAnalysis.customerAmount')).toBe('$20.0000')
    first.resolve(report({ revenue: 999 }))
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.customerAmount')).toBe('$20.0000')
    expect(showError).not.toHaveBeenCalled()
  })

  it('ignores an aborted request error while the next report remains loading', async () => {
    const first = deferred<ProfitAnalysisReport>()
    const second = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
    const wrapper = mountView()
    await flushPromises()
    await choose(wrapper, 0, 'Other group')
    first.reject(new Error('canceled'))
    await flushPromises()
    expect(showError).not.toHaveBeenCalled()
    expect(button(wrapper, 'admin.profitAnalysis.refresh').attributes('disabled')).toBeDefined()
    second.resolve(report())
    await flushPromises()
    expect(button(wrapper, 'admin.profitAnalysis.refresh').attributes('disabled')).toBeUndefined()
  })

  it('shows the API error and allows a successful refresh afterward', async () => {
    getProfitAnalysis.mockRejectedValueOnce({ status: 500, message: 'internal error' }).mockResolvedValueOnce(report())
    const wrapper = mountView()
    await flushPromises()
    expect(showError).toHaveBeenCalledTimes(1)
    expect(showError).toHaveBeenCalledWith('internal error')
    expect(button(wrapper, 'admin.profitAnalysis.refresh').attributes('disabled')).toBeUndefined()
    await button(wrapper, 'admin.profitAnalysis.refresh').trigger('click')
    await flushPromises()
    expect(getProfitAnalysis).toHaveBeenCalledTimes(2)
    expect(metricValue(wrapper, 'admin.profitAnalysis.grossProfit')).toBe('$4.0000')
  })

  it('clears amounts from the previous filters when the new report fails and supports retry', async () => {
    getProfitAnalysis.mockResolvedValueOnce(report()).mockRejectedValueOnce({ status: 500, message: 'internal error' }).mockResolvedValueOnce(report({ revenue: 25 }))
    const wrapper = mountView()
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.customerAmount')).toBe('$10.0000')
    await choose(wrapper, 0, 'Other group')
    expect(lastFilters().group_id).toBe(32)
    expect(showError).toHaveBeenCalledWith('internal error')
    expect(metricValue(wrapper, 'admin.profitAnalysis.customerAmount')).toBe('—')
    expect(wrapper.find('[data-test="profit-load-error"]').exists()).toBe(true)
    expect(wrapper.get('tbody').text()).not.toContain('Banana account')
    expect(wrapper.find('[data-test="trend"]').exists()).toBe(false)
    await button(wrapper, 'admin.profitAnalysis.refresh').trigger('click')
    await flushPromises()
    expect(lastFilters().group_id).toBe(32)
    expect(metricValue(wrapper, 'admin.profitAnalysis.customerAmount')).toBe('$25.0000')
  })

  it('renders an empty report and identifies image revenue without a cost rate', async () => {
    const response = report({ revenue: 0, profit: 0, margin: 0, unpriced_image_requests: 2, unpriced_image_revenue: 1.5 })
    response.daily = []
    response.accounts = []
    getProfitAnalysis.mockResolvedValueOnce(response)
    const wrapper = mountView()
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.margin')).toBe('0.00%')
    expect(wrapper.text()).toContain('admin.profitAnalysis.zeroRevenue')
    expect(wrapper.text()).toContain('admin.profitAnalysis.unpricedImageRequests 2')
    expect(wrapper.text()).toContain('$1.5000')
    expect(wrapper.find('[data-test="trend"]').exists()).toBe(false)
    expect(wrapper.get('tbody').text()).toBe('admin.profitAnalysis.noData')
  })

  it('renders loss margins below minus 100 percent using the API ratio', async () => {
    const response = report({ revenue: 1, estimated_cost: 3.5, profit: -2.5, margin: -2.5 })
    response.accounts[0] = { ...response.accounts[0]!, revenue: 1, estimated_cost: 3.5, profit: -2.5, margin: -2.5 }
    getProfitAnalysis.mockResolvedValueOnce(response)
    const wrapper = mountView()
    await flushPromises()
    expect(metricValue(wrapper, 'admin.profitAnalysis.margin')).toBe('-250.00%')
    expect(wrapper.get('tbody').text()).toContain('-250.00%')
  })

  it('does not drill down from an ungrouped ranking row with sentinel group id zero', async () => {
    const response = report()
    response.groups = [{ ...response.groups[0]!, group_id: 0, group_name: '' }]
    getProfitAnalysis.mockResolvedValue(response)
    const wrapper = mountView()
    await flushPromises()
    await button(wrapper, 'admin.profitAnalysis.groupTab').trigger('click')
    await wrapper.get('tbody tr').trigger('click')
    await flushPromises()
    expect(getProfitAnalysis).toHaveBeenCalledTimes(1)
    expect(lastFilters().group_id).toBeUndefined()
    expect(wrapper.get('tbody tr').classes()).not.toContain('cursor-pointer')
  })

  it('aborts the active report when the page is unmounted', async () => {
    const request = deferred<ProfitAnalysisReport>()
    getProfitAnalysis.mockReturnValueOnce(request.promise)
    const wrapper = mountView()
    await flushPromises()
    const signal = getProfitAnalysis.mock.calls[0]![1].signal as AbortSignal
    wrapper.unmount()
    request.reject(new Error('canceled'))
    await flushPromises()
    expect(signal.aborted).toBe(true)
    expect(showError).not.toHaveBeenCalled()
  })

  it('does not start a report if the group lookup finishes after the page is unmounted', async () => {
    const groups = deferred<Array<{ id: number; name: string }>>()
    getGroups.mockReturnValueOnce(groups.promise)
    const wrapper = mountView()
    await flushPromises()
    expect(getProfitAnalysis).not.toHaveBeenCalled()
    wrapper.unmount()
    groups.resolve([{ id: 31, name: 'Banana group' }])
    await flushPromises()
    expect(getProfitAnalysis).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
  })

  it('cancels pending account and customer search timers when the page is unmounted', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('input[placeholder="admin.profitAnalysis.searchAccount"]').setValue('pending')
    await wrapper.get('input[placeholder="admin.profitAnalysis.searchCustomer"]').setValue('pending')
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(listAccounts).not.toHaveBeenCalled()
    expect(searchUsers).not.toHaveBeenCalled()
  })
})
