import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProfitWorkbenchView from '../ProfitWorkbenchView.vue'
import Select from '@/components/common/Select.vue'
import type { ProfitAnalysisReport, ProfitRecalculationPreview, ProfitRecalculationScope } from '@/api/admin/profit'

const { getProfitAnalysis, previewProfitRecalculation, confirmProfitRecalculation, getGroups, searchUsers, showError, showSuccess } = vi.hoisted(() => ({
  getProfitAnalysis: vi.fn(), previewProfitRecalculation: vi.fn(), confirmProfitRecalculation: vi.fn(),
  getGroups: vi.fn(), searchUsers: vi.fn(), showError: vi.fn(), showSuccess: vi.fn()
}))
vi.mock('@/api/admin/profit', () => ({ adminProfitAPI: { getProfitAnalysis, previewProfitRecalculation, confirmProfitRecalculation } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAllIncludingInactive: getGroups }, usage: { searchUsers } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))

const dateRangeStub = { name: 'DateRangePicker', props: ['startDate', 'endDate'], emits: ['change', 'update:startDate', 'update:endDate'], template: '<div data-test="date-range" />' }
const dialogStub = { name: 'BaseDialog', props: ['show', 'title'], emits: ['close'], template: '<div v-if="show" role="dialog"><slot /><slot name="footer" /></div>' }
const wrappers: VueWrapper[] = []
const scope: ProfitRecalculationScope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', group_id: 31, multiplier: '0.6' }

function source(): ProfitAnalysisReport {
  return {
    summary: { requests: 2, revenue: 1000, estimated_cost: 350, profit: 650, margin: 0.65, cost_coverage: 1, image_count: 0, manual_adjustment: 0, unpriced_image_requests: 0, unpriced_image_revenue: 0 },
    daily: [
      { date: '2026-12-01', revenue: 400, estimated_cost: 140, profit: 260, manual_adjustment: 0 },
      { date: '2026-12-02', revenue: 600, estimated_cost: 210, profit: 390, manual_adjustment: 0 }
    ], accounts: [], users: [], groups: [], models: [], adjustments: []
  }
}
function preview(changes: Partial<ProfitRecalculationPreview> = {}): ProfitRecalculationPreview {
  return { id: 'preview-123', scope: { ...scope }, matched_records: 2, revenue: 1000, old_cost: 350, old_profit: 650, new_cost: 600, new_profit: 400, cost_delta: 250, profit_delta: -250, unknown_cost_records: 0, expires_at: new Date(Date.now() + 600000).toISOString(), confirmed: false, ...changes }
}
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}
async function mountView(mode: 'recalculate' | 'reference' = 'recalculate', realDialog = false) {
  const wrapper = mount(ProfitWorkbenchView, { props: { mode }, global: { stubs: {
    AppLayout: { template: '<main><slot /></main>' }, DateRangePicker: dateRangeStub,
    BaseDialog: realDialog ? false : dialogStub, ProfitPageNav: true, RouterLink: { props: ['to'], template: '<a><slot /></a>' }, Icon: true, teleport: true
  } } })
  wrappers.push(wrapper)
  await flushPromises()
  wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: scope.start_date, endDate: scope.end_date })
  await flushPromises()
  return wrapper
}
async function fillScope(wrapper: VueWrapper) {
  const select = wrapper.findComponent(Select)
  await select.get('button.select-trigger').trigger('click')
  const option = select.findAll('[role="option"]').find(item => item.text() === 'Group A')!
  await option.trigger('click')
  await wrapper.get('[data-test="scope-multiplier"]').setValue('0.6')
}
async function submit(wrapper: VueWrapper) {
  await wrapper.get('[data-test="scope-form"]').trigger('submit')
  await flushPromises()
}

beforeEach(() => {
  getProfitAnalysis.mockReset().mockResolvedValue(source())
  previewProfitRecalculation.mockReset().mockResolvedValue(preview())
  confirmProfitRecalculation.mockReset().mockResolvedValue(preview({ confirmed: true }))
  getGroups.mockReset().mockResolvedValue([{ id: 31, name: 'Group A' }])
  searchUsers.mockReset().mockResolvedValue([{ id: 11, email: 'customer@example.test' }])
  showError.mockReset()
  showSuccess.mockReset()
})
afterEach(() => { for (const wrapper of wrappers.splice(0)) wrapper.unmount(); vi.useRealTimers(); vi.restoreAllMocks() })

describe('scoped profit workbench', () => {
  it('does not calculate or write on mount and requires a specific scope', async () => {
    const wrapper = await mountView()
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
    await wrapper.get('[data-test="scope-multiplier"]').setValue('0.6')
    await submit(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidScope')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })

  it('generates a scoped preview without confirming, and cancellation does not save', async () => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    expect(previewProfitRecalculation).toHaveBeenCalledWith(expect.objectContaining({ start_date: '2026-12-01', end_date: '2026-12-02', group_id: 31, multiplier: '0.6' }))
    expect(wrapper.get('[data-test="preview-cost"]').text()).toContain('600.0000')
    expect(wrapper.get('[data-test="preview-profit"]').text()).toContain('400.0000')
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    await wrapper.get('[data-test="cancel-confirm"]').trigger('click')
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(true)
  })

  it('saves only after explicit confirmation, only sends the preview id, and refreshes saved data', async () => {
    const saving = deferred<ProfitRecalculationPreview>()
    confirmProfitRecalculation.mockReturnValue(saving.promise)
    const updated = source()
    updated.summary.estimated_cost = 600
    updated.summary.profit = 400
    updated.summary.margin = 0.4
    getProfitAnalysis.mockResolvedValue(updated)
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="confirm-save"]').trigger('click')
    await wrapper.get('[data-test="confirm-save"]').trigger('click')
    expect(confirmProfitRecalculation).toHaveBeenCalledTimes(1)
    expect(confirmProfitRecalculation).toHaveBeenCalledWith('preview-123')
    expect(wrapper.get('[data-test="cancel-confirm"]').attributes('disabled')).toBeDefined()
    saving.resolve(preview({ confirmed: true }))
    await flushPromises()
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    expect(getProfitAnalysis).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('600.0000')
    expect(previewProfitRecalculation).toHaveBeenCalledTimes(1)
    expect(showSuccess).toHaveBeenCalledTimes(1)
  })

  it('keeps a successful save distinct from refresh failure and retries GET without another write', async () => {
    getProfitAnalysis.mockRejectedValueOnce(new Error('offline')).mockResolvedValue(source())
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="confirm-save"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="save-notice"]').text()).toContain('savedRefreshFailed')
    await wrapper.get('[data-test="refresh-saved"]').trigger('click')
    await flushPromises()
    expect(confirmProfitRecalculation).toHaveBeenCalledTimes(1)
    expect(getProfitAnalysis).toHaveBeenCalledTimes(2)
  })

  it('invalidates a preview and closes confirmation immediately when a setting changes', async () => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="scope-multiplier"]').setValue('0.7')
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })

  it('ignores a preview response that finishes after the scope changes', async () => {
    const pending = deferred<ProfitRecalculationPreview>()
    previewProfitRecalculation.mockReturnValue(pending.promise)
    const wrapper = await mountView()
    await fillScope(wrapper)
    await wrapper.get('[data-test="scope-form"]').trigger('submit')
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: '2026-12-02', endDate: '2026-12-02' })
    await flushPromises()
    pending.resolve(preview())
    await flushPromises()
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
  })

  it('disallows expired and zero-record previews', async () => {
    previewProfitRecalculation.mockResolvedValue(preview({ expires_at: new Date(Date.now() - 1000).toISOString() }))
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    expect(wrapper.get('[data-test="open-confirm"]').attributes('disabled')).toBeDefined()
    previewProfitRecalculation.mockResolvedValue(preview({ matched_records: 0 }))
    await submit(wrapper)
    expect(wrapper.get('[data-test="open-confirm"]').attributes('disabled')).toBeDefined()
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })

  it('rejects a changed or expired server snapshot and requires a new preview', async () => {
    confirmProfitRecalculation.mockRejectedValue({ status: 409 })
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="confirm-save"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('stalePreview')
    expect(getProfitAnalysis).not.toHaveBeenCalled()
  })

  it('preserves the same preview id after an uncertain network save for an idempotent retry', async () => {
    confirmProfitRecalculation.mockRejectedValueOnce(new Error('timeout')).mockResolvedValue(preview({ confirmed: true }))
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="confirm-save"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('saveFailed')
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="confirm-save"]').trigger('click')
    await flushPromises()
    expect(confirmProfitRecalculation.mock.calls).toEqual([['preview-123'], ['preview-123']])
  })

  it('supports group and customer intersection using the selected search result', async () => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    await wrapper.get('[data-test="scope-user"]').trigger('focus')
    await flushPromises()
    await wrapper.get('[data-test="select-user"]').trigger('click')
    await submit(wrapper)
    expect(previewProfitRecalculation).toHaveBeenCalledWith(expect.objectContaining({ user_id: 11, group_id: 31 }))
  })

  it('does not silently broaden the scope when a customer email was typed but not selected', async () => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    await wrapper.get('[data-test="scope-user"]').setValue('customer@example.test')
    await submit(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('selectCustomer')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })

  it('invalidates an existing group preview when an unselected customer search is typed', async () => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await wrapper.get('[data-test="scope-user"]').setValue('another@example.test')
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })

  it('renders the actual confirmation dialog with scope and does not save on cancellation', async () => {
    const wrapper = await mountView('recalculate', true)
    await fillScope(wrapper)
    await submit(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="dialog"]').text()).toContain('2026-12-01')
    expect(wrapper.get('[role="dialog"]').text()).toContain('confirmWarning')
    await wrapper.get('[data-test="cancel-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })

  it('reference mode only reads consumption and calculates without any mutation API', async () => {
    const wrapper = await mountView('reference')
    await fillScope(wrapper)
    await submit(wrapper)
    expect(getProfitAnalysis).toHaveBeenCalledWith(expect.objectContaining({ group_id: 31, start_date: scope.start_date, end_date: scope.end_date }))
    expect(getProfitAnalysis.mock.calls[0]![0]).not.toHaveProperty('image_cost_per_image')
    expect(wrapper.get('[data-test="result-revenue"]').text()).toContain('1,000.0000')
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('600.0000')
    expect(wrapper.get('[data-test="result-profit"]').text()).toContain('400.0000')
    expect(wrapper.get('[data-test="result-margin"]').text()).toBe('40.00%')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="open-confirm"]').exists()).toBe(false)
  })

  it.each(['', '-1', 'NaN', '0.0000001', '1000001'])('rejects invalid multiplier %j before calling an API', async multiplier => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    await wrapper.get('[data-test="scope-multiplier"]').setValue(multiplier)
    await submit(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidMultiplier')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })

  it.each([
    ['2026-12-02', '2026-12-01'], ['2026-02-30', '2026-12-01'], ['2024-01-01', '2026-12-01']
  ])('rejects invalid or overlong dates %s to %s', async (startDate, endDate) => {
    const wrapper = await mountView()
    await fillScope(wrapper)
    wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate, endDate })
    await submit(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidDate')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })

  it('warns when original costs are unknown instead of pretending the comparison is complete', async () => {
    previewProfitRecalculation.mockResolvedValue(preview({ unknown_cost_records: 1 }))
    const wrapper = await mountView()
    await fillScope(wrapper)
    await submit(wrapper)
    expect(wrapper.get('[data-test="unknown-cost"]').text()).toContain('unknownCost')
  })
})
