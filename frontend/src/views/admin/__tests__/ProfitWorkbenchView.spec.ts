import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProfitWorkbenchView from '../ProfitWorkbenchView.vue'
import Select from '@/components/common/Select.vue'
import type { ProfitRecalculationDetail, ProfitRecalculationDetails, ProfitRecalculationPreview, ProfitRecalculationScope } from '@/api/admin/profit'

const { getProfitAnalysis, getProfitRecalculationDetails, previewProfitRecalculation, confirmProfitRecalculation, getGroups, searchUsers, showError, showSuccess } = vi.hoisted(() => ({ getProfitAnalysis: vi.fn(), getProfitRecalculationDetails: vi.fn(), previewProfitRecalculation: vi.fn(), confirmProfitRecalculation: vi.fn(), getGroups: vi.fn(), searchUsers: vi.fn(), showError: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api/admin/profit', () => ({ adminProfitAPI: { getProfitAnalysis, getProfitRecalculationDetails, previewProfitRecalculation, confirmProfitRecalculation } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAllIncludingInactive: getGroups }, usage: { searchUsers } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))

const dateRangeStub = { name: 'DateRangePicker', props: ['startDate', 'endDate'], emits: ['change', 'update:startDate', 'update:endDate'], template: '<div data-test="date-range" />' }
const dialogStub = { name: 'BaseDialog', props: ['show', 'title'], emits: ['close'], template: '<div v-if="show" role="dialog"><slot /><slot name="footer" /></div>' }
const wrappers: VueWrapper[] = []
const scope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', group_id: 31 }
function detail(id: number, changes: Partial<ProfitRecalculationDetail> = {}): ProfitRecalculationDetail {
  return { usage_log_id: id, created_at: `2026-12-0${id}T12:00:00Z`, user_id: 11, user_email: 'customer@example.test', group_id: 31, group_name: 'Group A', model: 'model-a', revenue: id === 1 ? 400 : 600, cost: id === 1 ? 140 : 210, profit: id === 1 ? 260 : 390, cost_known: true, ...changes }
}
function details(changes: Partial<ProfitRecalculationDetails> = {}): ProfitRecalculationDetails { return { items: [detail(1), detail(2)], total: 2, page: 1, page_size: 20, ...changes } }
function preview(input: ProfitRecalculationScope, changes: Partial<ProfitRecalculationPreview> = {}): ProfitRecalculationPreview {
  const items = input.items ?? []
  const revenue = items.reduce((sum, item) => sum + detail(item.usage_log_id).revenue, 0)
  const oldCost = items.reduce((sum, item) => sum + detail(item.usage_log_id).cost, 0)
  const cost = items.reduce((sum, item) => sum + detail(item.usage_log_id).revenue * Number(item.multiplier), 0)
  return { id: 'preview-123', scope: input, matched_records: items.length, revenue, old_cost: oldCost, old_profit: revenue - oldCost, new_cost: cost, new_profit: revenue - cost, cost_delta: cost - oldCost, profit_delta: oldCost - cost, unknown_cost_records: 0, expires_at: new Date(Date.now() + 600000).toISOString(), confirmed: false, ...changes }
}
function deferred<T>() { let resolve!: (value: T) => void; let reject!: (error: unknown) => void; const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no }); return { promise, resolve, reject } }
async function mountView(mode: 'recalculate' | 'reference' = 'recalculate', realDialog = false) {
  const wrapper = mount(ProfitWorkbenchView, { props: { mode }, global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, DateRangePicker: dateRangeStub, BaseDialog: realDialog ? false : dialogStub, ProfitPageNav: true, RouterLink: { props: ['to'], template: '<a><slot /></a>' }, Icon: true, teleport: true } } })
  wrappers.push(wrapper); await flushPromises()
  wrapper.findComponent(dateRangeStub).vm.$emit('change', { startDate: scope.start_date, endDate: scope.end_date }); await flushPromises()
  return wrapper
}
async function group(wrapper: VueWrapper, label = 'Group A') { const select = wrapper.findComponent(Select); await select.get('button.select-trigger').trigger('click'); await select.findAll('[role="option"]').find(item => item.text() === label)!.trigger('click') }
async function query(wrapper: VueWrapper) { await wrapper.get('[data-test="scope-form"]').trigger('submit'); await flushPromises() }
async function ready(mode: 'recalculate' | 'reference' = 'recalculate', realDialog = false) { const wrapper = await mountView(mode, realDialog); await group(wrapper); await query(wrapper); return wrapper }
const row = (wrapper: VueWrapper, id: number) => wrapper.get(`[data-row-id="${id}"]`)
async function rate(wrapper: VueWrapper, id: number, value: string) { await row(wrapper, id).get('[data-test="row-multiplier"]').setValue(value) }
async function calculate(wrapper: VueWrapper) { await wrapper.get('[data-test="run-calculation"]').trigger('click'); await flushPromises() }
async function confirm(wrapper: VueWrapper) { await wrapper.get('[data-test="open-confirm"]').trigger('click'); await wrapper.get('[data-test="confirm-save"]').trigger('click'); await flushPromises() }

beforeEach(() => {
  getProfitAnalysis.mockReset()
  getProfitRecalculationDetails.mockReset().mockResolvedValue(details())
  previewProfitRecalculation.mockReset().mockImplementation(async input => preview(input))
  confirmProfitRecalculation.mockReset().mockResolvedValue({ confirmed: true })
  getGroups.mockReset().mockResolvedValue([{ id: 31, name: 'Group A' }, { id: 32, name: 'Group B' }])
  searchUsers.mockReset().mockResolvedValue([{ id: 11, email: 'customer@example.test' }])
  showError.mockReset(); showSuccess.mockReset()
})
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.useRealTimers(); vi.restoreAllMocks() })

describe('row-level profit workbench', () => {
  it('has no aggregate multiplier and does not query or write on mount', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="scope-multiplier"]').exists()).toBe(false)
    expect(getProfitRecalculationDetails).not.toHaveBeenCalled(); expect(previewProfitRecalculation).not.toHaveBeenCalled()
    await query(wrapper); expect(wrapper.get('[role="alert"]').text()).toContain('invalidScope')
    expect(getProfitRecalculationDetails).not.toHaveBeenCalled()
  })
  it('queries scoped paginated rows with initially empty per-row multipliers', async () => {
    const wrapper = await ready()
    expect(getProfitRecalculationDetails).toHaveBeenCalledWith(expect.objectContaining({ start_date: scope.start_date, end_date: scope.end_date, group_id: 31, page: 1, page_size: 20 }))
    expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(2)
    expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('')
    expect(row(wrapper, 1).get('[data-test="row-new-cost"]').text()).toBe('—')
  })
  it('previews separately rated selected rows and does not send a scope-wide multiplier', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, '0.8'); await calculate(wrapper)
    expect(row(wrapper, 1).get('[data-test="row-new-cost"]').text()).toContain('200.0000')
    expect(row(wrapper, 2).get('[data-test="row-new-cost"]').text()).toContain('480.0000')
    expect(previewProfitRecalculation).toHaveBeenCalledWith(expect.objectContaining({ items: [{ usage_log_id: 1, multiplier: '0.5' }, { usage_log_id: 2, multiplier: '0.8' }] }))
    expect(previewProfitRecalculation.mock.calls[0]![0]).not.toHaveProperty('multiplier')
    expect(wrapper.get('[data-test="preview-cost"]').text()).toContain('680.0000')
    expect(wrapper.get('[data-test="preview-profit"]').text()).toContain('320.0000')
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('only includes an edited selected row, leaving an unedited row untouched', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    expect(previewProfitRecalculation.mock.calls[0]![0].items).toEqual([{ usage_log_id: 1, multiplier: '0.5' }])
    expect(row(wrapper, 2).get('[data-test="row-new-cost"]').text()).toBe('—')
  })
  it('clearing a multiplier deselects that row and invalidates its preview', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper); await rate(wrapper, 1, '')
    expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="select-row"]').element.checked).toBe(false)
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="run-calculation"]').attributes('disabled')).toBeDefined()
  })
  it('lets a user explicitly exclude an edited row', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, '0.8')
    await row(wrapper, 2).get('[data-test="select-row"]').setValue(false); await calculate(wrapper)
    expect(previewProfitRecalculation.mock.calls[0]![0].items).toEqual([{ usage_log_id: 1, multiplier: '0.5' }])
  })
  it('requires a multiplier when an empty row is manually selected', async () => {
    const wrapper = await ready(); await row(wrapper, 1).get('[data-test="select-row"]').setValue(true); await calculate(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidSelectedRows'); expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it.each(['bad', '-1', '0.1234567', '1000001'])('never silently skips an initially invalid edited row %s', async value => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, value); await calculate(wrapper)
    expect(row(wrapper, 2).get<HTMLInputElement>('[data-test="select-row"]').element.checked).toBe(true)
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidSelectedRows'); expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it('reference mode only calculates selected detail rows and never calls mutation or aggregate APIs', async () => {
    const wrapper = await ready('reference'); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, '0.8'); await calculate(wrapper)
    expect(wrapper.get('[data-test="result-revenue"]').text()).toContain('1,000.0000')
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('680.0000')
    expect(wrapper.get('[data-test="result-profit"]').text()).toContain('320.0000')
    expect(previewProfitRecalculation).not.toHaveBeenCalled(); expect(confirmProfitRecalculation).not.toHaveBeenCalled(); expect(getProfitAnalysis).not.toHaveBeenCalled()
  })
  it('supports zero rate and loss-making multipliers independently', async () => {
    const wrapper = await ready('reference'); await rate(wrapper, 1, '0'); await rate(wrapper, 2, '2'); await calculate(wrapper)
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('1,200.0000'); expect(wrapper.get('[data-test="result-profit"]').text()).toContain('-$200.0000')
  })
  it('cancels confirmation without saving and lists each selected rate', async () => {
    const wrapper = await ready('recalculate', true); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, '0.8'); await calculate(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    expect(wrapper.get('[data-test="confirm-row-rates"]').text()).toContain('#1 · 0.5×')
    expect(wrapper.get('[data-test="confirm-row-rates"]').text()).toContain('#2 · 0.8×')
    await wrapper.get('[data-test="cancel-confirm"]').trigger('click'); expect(confirmProfitRecalculation).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(true)
  })
  it('confirms only the preview id once and refreshes the detail list, not an aggregate report', async () => {
    const pending = deferred<ProfitRecalculationPreview>(); confirmProfitRecalculation.mockReturnValue(pending.promise)
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click'); await wrapper.get('[data-test="confirm-save"]').trigger('click'); await wrapper.get('[data-test="confirm-save"]').trigger('click')
    expect(confirmProfitRecalculation).toHaveBeenCalledTimes(1); expect(confirmProfitRecalculation).toHaveBeenCalledWith('preview-123')
    getProfitRecalculationDetails.mockResolvedValue(details({ items: [detail(1, { cost: 200, profit: 200 }), detail(2)] }))
    pending.resolve(preview({ ...scope, items: [{ usage_log_id: 1, multiplier: '0.5' }] }, { confirmed: true })); await flushPromises()
    expect(getProfitRecalculationDetails).toHaveBeenCalledTimes(2); expect(getProfitAnalysis).not.toHaveBeenCalled()
    expect(row(wrapper, 1).get('[data-test="old-cost"]').text()).toContain('200.0000')
    expect(row(wrapper, 2).get('[data-test="old-cost"]').text()).toContain('210.0000')
    expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('')
    expect(wrapper.get('[data-test="save-notice"]').text()).toBe('admin.profitWorkbench.saved')
  })
  it('does not report refreshed data before the successful save refresh GET resolves', async () => {
    const next = deferred<ProfitRecalculationDetails>(); const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    getProfitRecalculationDetails.mockReturnValue(next.promise); await confirm(wrapper)
    expect(wrapper.text()).not.toContain('admin.profitWorkbench.saved ')
    next.resolve(details()); await flushPromises(); expect(wrapper.get('[data-test="save-notice"]').text()).toBe('admin.profitWorkbench.saved')
  })
  it('retries a failed post-save refresh with GET only', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    getProfitRecalculationDetails.mockRejectedValueOnce(new Error('offline')); await confirm(wrapper)
    expect(wrapper.get('[data-test="save-notice"]').text()).toContain('savedRefreshFailed')
    getProfitRecalculationDetails.mockResolvedValue(details()); await wrapper.get('[data-test="refresh-saved"]').trigger('click'); await flushPromises()
    expect(confirmProfitRecalculation).toHaveBeenCalledTimes(1); expect(previewProfitRecalculation).toHaveBeenCalledTimes(1)
  })
  it('keeps the same preview for safe idempotent retry after an uncertain network result', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    confirmProfitRecalculation.mockRejectedValueOnce(new Error('network')); await confirm(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('saveFailed'); expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(true)
    await confirm(wrapper); expect(confirmProfitRecalculation.mock.calls.map(call => call[0])).toEqual(['preview-123', 'preview-123'])
  })
  it('invalidates preview after any selected-row multiplier edit', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper); await wrapper.get('[data-test="open-confirm"]').trigger('click'); await rate(wrapper, 1, '0.7')
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false); expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })
  it('drops stale previews on 409 and requires previewing again', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    confirmProfitRecalculation.mockRejectedValueOnce({ response: { status: 409 } }); await confirm(wrapper)
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false); expect(wrapper.get('[role="alert"]').text()).toContain('stalePreview')
  })
  it('blocks expired previews', async () => {
    previewProfitRecalculation.mockImplementation(async input => preview(input, { expires_at: new Date(Date.now() - 1000).toISOString() }))
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    expect(wrapper.get('[data-test="open-confirm"]').attributes('disabled')).toBeDefined(); expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('clears rows, drafts and preview when changing scope or an unselected email', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper); await wrapper.get('[data-test="scope-user"]').setValue('not-selected@example.test')
    expect(wrapper.find('[data-test="detail-list"]').exists()).toBe(false); expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    await query(wrapper); expect(wrapper.get('[role="alert"]').text()).toContain('selectCustomer')
  })
  it('queries a group/customer intersection after selecting the search result', async () => {
    const wrapper = await mountView(); await group(wrapper); await wrapper.get('[data-test="scope-user"]').trigger('focus'); await flushPromises(); await wrapper.get('[data-test="select-user"]').trigger('click'); await query(wrapper)
    expect(getProfitRecalculationDetails).toHaveBeenCalledWith(expect.objectContaining({ group_id: 31, user_id: 11 }))
  })
  it('warns before page changes with unsaved edits and cancellation preserves them', async () => {
    getProfitRecalculationDetails.mockResolvedValue(details({ total: 21 }))
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await wrapper.get('[data-test="next-page"]').trigger('click')
    expect(getProfitRecalculationDetails).toHaveBeenCalledTimes(1); expect(wrapper.find('[data-test="confirm-page-change"]').exists()).toBe(true)
    await wrapper.get('[data-test="cancel-page-change"]').trigger('click'); expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('0.5')
    await wrapper.get('[data-test="next-page"]').trigger('click'); getProfitRecalculationDetails.mockResolvedValue(details({ items: [detail(3)], total: 21, page: 2 })); await wrapper.get('[data-test="confirm-page-change"]').trigger('click'); await flushPromises()
    expect(getProfitRecalculationDetails.mock.calls[1]![0].page).toBe(2); expect(wrapper.find('[data-row-id="1"]').exists()).toBe(false); expect(row(wrapper, 3).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('')
  })
  it('shows unknown costs as unknown rather than known zero', async () => {
    getProfitRecalculationDetails.mockResolvedValue(details({ items: [detail(1, { cost: 0, profit: 0, cost_known: false })] }))
    const wrapper = await ready(); expect(row(wrapper, 1).get('[data-test="old-cost"]').text()).toBe('—'); expect(row(wrapper, 1).get('[data-test="old-profit"]').text()).toBe('—')
  })
  it('rejects malformed detail responses and never calculates previous rows after loading fails', async () => {
    getProfitRecalculationDetails.mockResolvedValueOnce(details({ items: [detail(1, { revenue: NaN })] })).mockRejectedValueOnce(new Error('offline'))
    const wrapper = await ready(); expect(wrapper.get('[role="alert"]').text()).toContain('loadDetailsFailed'); expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(0)
    await query(wrapper); expect(wrapper.find('[data-test="run-calculation"]').exists()).toBe(false); expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it('ignores an old list response after the scope changes', async () => {
    const pending = deferred<ProfitRecalculationDetails>(); getProfitRecalculationDetails.mockReturnValue(pending.promise)
    const wrapper = await mountView(); await group(wrapper); await wrapper.get('[data-test="scope-form"]').trigger('submit'); await group(wrapper, 'Group B'); pending.resolve(details()); await flushPromises()
    expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(0)
  })
})
