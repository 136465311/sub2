import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProfitWorkbenchView from '../ProfitWorkbenchView.vue'
import Select from '@/components/common/Select.vue'
import type { ProfitRecalculationGroup, ProfitRecalculationGroups, ProfitRecalculationPreview, ProfitRecalculationScope } from '@/api/admin/profit'

const { getProfitAnalysis, getProfitRecalculationGroups, previewProfitRecalculation, confirmProfitRecalculation, getGroups, searchUsers, showError, showSuccess } = vi.hoisted(() => ({ getProfitAnalysis: vi.fn(), getProfitRecalculationGroups: vi.fn(), previewProfitRecalculation: vi.fn(), confirmProfitRecalculation: vi.fn(), getGroups: vi.fn(), searchUsers: vi.fn(), showError: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api/admin/profit', () => ({ adminProfitAPI: { getProfitAnalysis, getProfitRecalculationGroups, previewProfitRecalculation, confirmProfitRecalculation } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAllIncludingInactive: getGroups }, usage: { searchUsers } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))

const dateRangeStub = { name: 'DateRangePicker', props: ['startDate', 'endDate'], emits: ['change', 'update:startDate', 'update:endDate'], template: '<div data-test="date-range" />' }
const dialogStub = { name: 'BaseDialog', props: ['show', 'title'], emits: ['close'], template: '<div v-if="show" role="dialog"><slot /><slot name="footer" /></div>' }
const wrappers: VueWrapper[] = []
const scope = { start_date: '2026-12-01', end_date: '2026-12-02', timezone: 'UTC', group_id: 31 }
function detail(id: number, changes: Partial<ProfitRecalculationGroup> = {}): ProfitRecalculationGroup {
  return { group_key: `${id + 10}:31`, user_id: id + 10, user_email: `customer-${id + 10}@example.test`, group_id: 31, group_name: 'Group A', request_count: id === 1 ? 45 : 1001, first_created_at: '2026-12-01T12:00:00Z', last_created_at: '2026-12-02T12:00:00Z', revenue: id === 1 ? 400 : 600, revenue_exact: id === 1 ? '400' : '600', cost: id === 1 ? 140 : 210, profit: id === 1 ? 260 : 390, cost_known: true, upstream_base_cost: id === 1 ? 140 : 210, upstream_base_cost_exact: id === 1 ? '140' : '210', upstream_base_known: true, upstream_multiplier_min: '0.8', upstream_multiplier_max: '0.8', upstream_multiplier_count: 1, upstream_multiplier_missing_records: 0, upstream_rate_source: 'account', upstream_observed_at: '2026-12-02T10:00:00Z', ...changes }
}
function details(changes: Partial<ProfitRecalculationGroups> = {}): ProfitRecalculationGroups { return { items: [detail(1), detail(2)], total: 2, page: 1, page_size: 20, ...changes } }
function preview(input: ProfitRecalculationScope, changes: Partial<ProfitRecalculationPreview> = {}): ProfitRecalculationPreview {
  const items = input.group_rates ?? []
  const revenue = items.reduce((sum, item) => sum + detail(item.user_id - 10).revenue, 0)
  const oldCost = items.reduce((sum, item) => sum + detail(item.user_id - 10).cost, 0)
  const cost = items.reduce((sum, item) => sum + detail(item.user_id - 10).upstream_base_cost! * Number(item.multiplier), 0)
  return { id: 'preview-123', scope: input, matched_records: items.reduce((sum, item) => sum + detail(item.user_id - 10).request_count, 0), revenue, old_cost: oldCost, old_profit: revenue - oldCost, new_cost: cost, new_profit: revenue - cost, cost_delta: cost - oldCost, profit_delta: oldCost - cost, unknown_cost_records: 0, expires_at: new Date(Date.now() + 600000).toISOString(), confirmed: false, ...changes }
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
const row = (wrapper: VueWrapper, id: number) => wrapper.get(`[data-row-id="${id + 10}:31"]`)
async function rate(wrapper: VueWrapper, id: number, value: string) { await row(wrapper, id).get('[data-test="row-multiplier"]').setValue(value) }
async function calculate(wrapper: VueWrapper) { await wrapper.get('[data-test="run-calculation"]').trigger('click'); await flushPromises() }
async function confirm(wrapper: VueWrapper) { await wrapper.get('[data-test="open-confirm"]').trigger('click'); await wrapper.get('[data-test="confirm-save"]').trigger('click'); await flushPromises() }

beforeEach(() => {
  getProfitAnalysis.mockReset()
  getProfitRecalculationGroups.mockReset().mockResolvedValue(details())
  previewProfitRecalculation.mockReset().mockImplementation(async input => preview(input))
  confirmProfitRecalculation.mockReset().mockResolvedValue({ confirmed: true })
  getGroups.mockReset().mockResolvedValue([{ id: 31, name: 'Group A' }, { id: 32, name: 'Group B' }])
  searchUsers.mockReset().mockResolvedValue([{ id: 11, email: 'customer@example.test' }])
  showError.mockReset(); showSuccess.mockReset()
})
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.useRealTimers(); vi.restoreAllMocks() })

describe('customer/group profit workbench', () => {
  it('has no aggregate multiplier and does not query or write on mount', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="scope-multiplier"]').exists()).toBe(false)
    expect(getProfitRecalculationGroups).not.toHaveBeenCalled(); expect(previewProfitRecalculation).not.toHaveBeenCalled()
    await query(wrapper); expect(wrapper.get('[role="alert"]').text()).toContain('invalidScope')
    expect(getProfitRecalculationGroups).not.toHaveBeenCalled()
  })
  it('queries scoped paginated rows with initially empty per-row multipliers', async () => {
    const wrapper = await ready()
    expect(getProfitRecalculationGroups).toHaveBeenCalledWith(expect.objectContaining({ start_date: scope.start_date, end_date: scope.end_date, group_id: 31, page: 1, page_size: 20 }))
    expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(2)
    expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('')
    expect(row(wrapper, 1).get('[data-test="row-new-cost"]').text()).toBe('—')
    expect(row(wrapper, 1).get('[data-test="request-count"]').text()).toContain('45')
    expect(row(wrapper, 2).get('[data-test="request-count"]').text()).toContain('1,001')
  })
  it.each(['recalculate', 'reference'] as const)('shows a read-only previous multiplier beside the new rate in %s mode', async mode => {
    const wrapper = await ready(mode)
    const previous = row(wrapper, 1).get('[data-test="old-multiplier"]')
    expect(previous.text()).toBe('0.800000×')
    expect(previous.element.parentElement?.getAttribute('title')).toContain('admin.profitWorkbench.oldMultiplierHint')
    expect(previous.element.parentElement?.getAttribute('title')).not.toContain('upstreamObservedAt')
    expect(previous.element.parentElement?.getAttribute('title')).not.toContain('2026')
    expect(row(wrapper, 1).get('[data-test="upstream-rate-source"]').text()).toBe('admin.profitWorkbench.upstreamRateAccount')
    expect(previous.find('input').exists()).toBe(false)
    expect(wrapper.findAll('th').map(th => th.text())).toContain('admin.profitWorkbench.newMultiplier')
    await rate(wrapper, 1, '0.6')
    expect(previous.text()).toBe('0.800000×')
    expect(row(wrapper, 1).get('[data-test="row-new-cost"]').text()).toContain('84.0000')
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('shows saved default or zero account settings without depending on probe timestamps', async () => {
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { upstream_multiplier_min: '1', upstream_multiplier_max: '1', upstream_observed_at: null }), detail(2, { upstream_multiplier_min: '0', upstream_multiplier_max: '0', upstream_observed_at: null })] }))
    const wrapper = await ready()
    expect(wrapper.findAll('[data-test="old-multiplier"]').map(cell => cell.text())).toEqual(['1.000000×', '0.000000×'])
    expect(wrapper.findAll('[data-test="upstream-rate-source"]').map(cell => cell.text())).toEqual(['admin.profitWorkbench.upstreamRateAccount', 'admin.profitWorkbench.upstreamRateAccount'])
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it('does not infer missing account rates from known costs or customer consumption', async () => {
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { upstream_rate_source: 'unknown', upstream_multiplier_min: null, upstream_multiplier_max: null, upstream_multiplier_count: 0, upstream_multiplier_missing_records: 45 }), detail(2, { upstream_rate_source: 'unknown', upstream_multiplier_min: null, upstream_multiplier_max: null, upstream_multiplier_count: 0, upstream_multiplier_missing_records: 1001 })] }))
    const wrapper = await ready()
    expect(wrapper.findAll('[data-test="old-multiplier"]').map(cell => cell.text())).toEqual(['—', '—'])
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it('shows multiple saved account rates as a range and identifies missing account data', async () => {
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { upstream_multiplier_min: '0.5', upstream_multiplier_max: '0.8', upstream_multiplier_count: 2, upstream_multiplier_missing_records: 3, upstream_rate_source: 'mixed' })], total: 1 }))
    const wrapper = await ready()
    expect(row(wrapper, 1).get('[data-test="old-multiplier"]').text()).toBe('0.500000–0.800000×')
    expect(row(wrapper, 1).get('[data-test="multiple-upstream-rates"]').text()).toContain('multipleUpstreamRates')
    expect(row(wrapper, 1).get('[data-test="partial-unknown-rates"]').text()).toContain('partialUnknownRates')
    expect(row(wrapper, 1).get('[data-test="upstream-rate-source"]').text()).toContain('upstreamRateMixed')
  })
  it.each(['recalculate', 'reference'] as const)('keeps unknown historical bases visible but blocks %s calculation without revenue fallback', async mode => {
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { upstream_base_known: false, upstream_base_cost: 0, upstream_base_cost_exact: '0' })], total: 1 }))
    const wrapper = await ready(mode)
    expect(row(wrapper, 1).get('[data-test="upstream-base"]').text()).toBe('—')
    expect(row(wrapper, 1).get('[data-test="unknown-upstream-base"]').text()).toContain('unknownUpstreamBase')
    await rate(wrapper, 1, '2'); await calculate(wrapper)
    expect(row(wrapper, 1).get('[data-test="row-new-cost"]').text()).toBe('—')
    expect(wrapper.get('[role="alert"]').text()).toContain('unknownUpstreamBase')
    expect(previewProfitRecalculation).not.toHaveBeenCalled(); expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('uses an entered account multiplier with a known base even if original account data is unavailable', async () => {
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { upstream_rate_source: 'unknown', upstream_multiplier_min: null, upstream_multiplier_max: null, upstream_multiplier_count: 0 })], total: 1 }))
    const wrapper = await ready('reference'); await rate(wrapper, 1, '2'); await calculate(wrapper)
    expect(row(wrapper, 1).get('[data-test="old-multiplier"]').text()).toBe('—')
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('280.0000')
    expect(wrapper.get('[data-test="result-profit"]').text()).toContain('120.0000')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it('previews upstream pricing explicitly and rejects an unexpectedly legacy response', async () => {
    previewProfitRecalculation.mockImplementationOnce(async input => preview({ ...input, rate_basis: undefined }))
    const wrapper = await ready(); await rate(wrapper, 1, '2'); await calculate(wrapper)
    expect(previewProfitRecalculation.mock.calls[0]![0].rate_basis).toBe('upstream')
    expect(wrapper.find('[data-test="open-confirm"]').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('previewFailed')
  })
  it('displays the persisted corrected upstream multiplier after save and refresh', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '1.2'); await calculate(wrapper)
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { cost: 168, profit: 232, upstream_rate_source: 'override', upstream_multiplier_min: '1.2', upstream_multiplier_max: '1.2' }), detail(2)] }))
    await confirm(wrapper)
    expect(row(wrapper, 1).get('[data-test="old-multiplier"]').text()).toBe('1.200000×')
    expect(row(wrapper, 1).get('[data-test="upstream-rate-source"]').text()).toContain('upstreamRateCorrected')
    expect(row(wrapper, 2).get('[data-test="old-multiplier"]').text()).toBe('0.800000×')
  })
  it('previews separately rated selected rows and does not send a scope-wide multiplier', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, '0.8'); await calculate(wrapper)
    expect(row(wrapper, 1).get('[data-test="row-new-cost"]').text()).toContain('70.0000')
    expect(row(wrapper, 2).get('[data-test="row-new-cost"]').text()).toContain('168.0000')
    expect(previewProfitRecalculation).toHaveBeenCalledWith(expect.objectContaining({ rate_basis: 'upstream', group_rates: [{ user_id: 11, group_id: 31, multiplier: '0.5' }, { user_id: 12, group_id: 31, multiplier: '0.8' }] }))
    expect(previewProfitRecalculation.mock.calls[0]![0]).not.toHaveProperty('multiplier')
    expect(previewProfitRecalculation.mock.calls[0]![0]).not.toHaveProperty('items')
    expect(wrapper.get('[data-test="preview-cost"]').text()).toContain('238.0000')
    expect(wrapper.get('[data-test="preview-profit"]').text()).toContain('762.0000')
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('only includes an edited selected row, leaving an unedited row untouched', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    expect(previewProfitRecalculation.mock.calls[0]![0].group_rates).toEqual([{ user_id: 11, group_id: 31, multiplier: '0.5' }])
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
    expect(previewProfitRecalculation.mock.calls[0]![0].group_rates).toEqual([{ user_id: 11, group_id: 31, multiplier: '0.5' }])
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
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('238.0000')
    expect(wrapper.get('[data-test="result-profit"]').text()).toContain('762.0000')
    expect(previewProfitRecalculation).not.toHaveBeenCalled(); expect(confirmProfitRecalculation).not.toHaveBeenCalled(); expect(getProfitAnalysis).not.toHaveBeenCalled()
  })
  it('supports zero rate and loss-making multipliers independently', async () => {
    const wrapper = await ready('reference'); await rate(wrapper, 1, '0'); await rate(wrapper, 2, '10'); await calculate(wrapper)
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('2,100.0000'); expect(wrapper.get('[data-test="result-profit"]').text()).toContain('-$1,100.0000')
  })
  it('cancels confirmation without saving and lists each selected rate', async () => {
    const wrapper = await ready('recalculate', true); await rate(wrapper, 1, '0.5'); await rate(wrapper, 2, '0.8'); await calculate(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click')
    expect(wrapper.get('[data-test="confirm-row-rates"]').text()).toContain('customer-11@example.test / Group A · 0.5×')
    expect(wrapper.get('[data-test="confirm-row-rates"]').text()).toContain('customer-12@example.test / Group A · 0.8×')
    await wrapper.get('[data-test="cancel-confirm"]').trigger('click'); expect(confirmProfitRecalculation).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(true)
  })
  it('confirms only the preview id once and refreshes the detail list, not an aggregate report', async () => {
    const pending = deferred<ProfitRecalculationPreview>(); confirmProfitRecalculation.mockReturnValue(pending.promise)
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    await wrapper.get('[data-test="open-confirm"]').trigger('click'); await wrapper.get('[data-test="confirm-save"]').trigger('click'); await wrapper.get('[data-test="confirm-save"]').trigger('click')
    expect(confirmProfitRecalculation).toHaveBeenCalledTimes(1); expect(confirmProfitRecalculation).toHaveBeenCalledWith('preview-123')
    getProfitRecalculationGroups.mockResolvedValue(details({ items: [detail(1, { cost: 70, profit: 330, upstream_rate_source: 'override', upstream_multiplier_min: '0.5', upstream_multiplier_max: '0.5' }), detail(2)] }))
    pending.resolve(preview({ ...scope, group_rates: [{ user_id: 11, group_id: 31, multiplier: '0.5' }] }, { confirmed: true })); await flushPromises()
    expect(getProfitRecalculationGroups).toHaveBeenCalledTimes(2); expect(getProfitAnalysis).not.toHaveBeenCalled()
    expect(row(wrapper, 1).get('[data-test="old-cost"]').text()).toContain('70.0000')
    expect(row(wrapper, 1).get('[data-test="old-multiplier"]').text()).toBe('0.500000×')
    expect(row(wrapper, 2).get('[data-test="old-multiplier"]').text()).toBe('0.800000×')
    expect(row(wrapper, 1).get('[data-test="upstream-rate-source"]').text()).toBe('admin.profitWorkbench.upstreamRateCorrected')
    expect(row(wrapper, 2).get('[data-test="old-cost"]').text()).toContain('210.0000')
    expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('')
    expect(wrapper.get('[data-test="save-notice"]').text()).toBe('admin.profitWorkbench.saved')
  })
  it('does not report refreshed data before the successful save refresh GET resolves', async () => {
    const next = deferred<ProfitRecalculationGroups>(); const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    getProfitRecalculationGroups.mockReturnValue(next.promise); await confirm(wrapper)
    expect(wrapper.text()).not.toContain('admin.profitWorkbench.saved ')
    next.resolve(details()); await flushPromises(); expect(wrapper.get('[data-test="save-notice"]').text()).toBe('admin.profitWorkbench.saved')
  })
  it('retries a failed post-save refresh with GET only', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    getProfitRecalculationGroups.mockRejectedValueOnce(new Error('offline')); await confirm(wrapper)
    expect(wrapper.get('[data-test="save-notice"]').text()).toContain('savedRefreshFailed')
    getProfitRecalculationGroups.mockResolvedValue(details()); await wrapper.get('[data-test="refresh-saved"]').trigger('click'); await flushPromises()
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
  it.each(['reason', 'code'])('explains the underlying request limit when preview returns it in %s', async field => {
    previewProfitRecalculation.mockRejectedValueOnce({ [field]: 'PROFIT_RECALCULATION_TOO_LARGE' })
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toBe('admin.profitWorkbench.tooManyRequests')
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('explains a server-side unknown upstream base without allowing confirmation', async () => {
    previewProfitRecalculation.mockRejectedValueOnce({ reason: 'UNKNOWN_PROFIT_UPSTREAM_BASE' })
    const wrapper = await ready(); await rate(wrapper, 1, '2'); await calculate(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toBe('admin.profitWorkbench.unknownUpstreamBase')
    expect(wrapper.find('[data-test="open-confirm"]').exists()).toBe(false)
    expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('clears rows, drafts and preview when changing scope or an unselected email', async () => {
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await calculate(wrapper); await wrapper.get('[data-test="scope-user"]').setValue('not-selected@example.test')
    expect(wrapper.find('[data-test="detail-list"]').exists()).toBe(false); expect(wrapper.find('[data-test="recalculation-preview"]').exists()).toBe(false)
    await query(wrapper); expect(wrapper.get('[role="alert"]').text()).toContain('selectCustomer')
  })
  it('queries a group/customer intersection after selecting the search result', async () => {
    getProfitRecalculationGroups.mockResolvedValue(details({ items: [detail(1)], total: 1 }))
    const wrapper = await mountView(); await group(wrapper); await wrapper.get('[data-test="scope-user"]').trigger('focus'); await flushPromises(); await wrapper.get('[data-test="select-user"]').trigger('click'); await query(wrapper)
    expect(getProfitRecalculationGroups).toHaveBeenCalledWith(expect.objectContaining({ group_id: 31, user_id: 11 }))
  })
  it('warns before page changes with unsaved edits and cancellation preserves them', async () => {
    getProfitRecalculationGroups.mockResolvedValue(details({ total: 21 }))
    const wrapper = await ready(); await rate(wrapper, 1, '0.5'); await wrapper.get('[data-test="next-page"]').trigger('click')
    expect(getProfitRecalculationGroups).toHaveBeenCalledTimes(1); expect(wrapper.find('[data-test="confirm-page-change"]').exists()).toBe(true)
    await wrapper.get('[data-test="cancel-page-change"]').trigger('click'); expect(row(wrapper, 1).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('0.5')
    await wrapper.get('[data-test="next-page"]').trigger('click'); getProfitRecalculationGroups.mockResolvedValue(details({ items: [detail(3)], total: 21, page: 2 })); await wrapper.get('[data-test="confirm-page-change"]').trigger('click'); await flushPromises()
    expect(getProfitRecalculationGroups.mock.calls[1]![0].page).toBe(2); expect(wrapper.find('[data-row-id="11:31"]').exists()).toBe(false); expect(row(wrapper, 3).get<HTMLInputElement>('[data-test="row-multiplier"]').element.value).toBe('')
  })
  it('shows unknown costs as unknown rather than known zero', async () => {
    getProfitRecalculationGroups.mockResolvedValue(details({ items: [detail(1, { cost: 0, profit: 0, cost_known: false })] }))
    const wrapper = await ready(); expect(row(wrapper, 1).get('[data-test="old-cost"]').text()).toBe('—'); expect(row(wrapper, 1).get('[data-test="old-profit"]').text()).toBe('—')
  })
  it('rejects malformed detail responses and never calculates previous rows after loading fails', async () => {
    getProfitRecalculationGroups.mockResolvedValueOnce(details({ items: [detail(1, { revenue: NaN })] })).mockRejectedValueOnce(new Error('offline'))
    const wrapper = await ready(); expect(wrapper.get('[role="alert"]').text()).toContain('loadDetailsFailed'); expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(0)
    await query(wrapper); expect(wrapper.find('[data-test="run-calculation"]').exists()).toBe(false); expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it('ignores an old list response after the scope changes', async () => {
    const pending = deferred<ProfitRecalculationGroups>(); getProfitRecalculationGroups.mockReturnValue(pending.promise)
    const wrapper = await mountView(); await group(wrapper); await wrapper.get('[data-test="scope-form"]').trigger('submit'); await group(wrapper, 'Group B'); pending.resolve(details()); await flushPromises()
    expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(0)
  })
  it('shows a many-request user/group as one editable total without a request ID or model column', async () => {
    getProfitRecalculationGroups.mockResolvedValue(details({ items: [detail(1, { request_count: 1001, revenue: 1000, revenue_exact: '1000', cost: 350, profit: 650, upstream_base_cost: 350, upstream_base_cost_exact: '350' })], total: 1 }))
    const wrapper = await ready('reference')
    expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-test="row-multiplier"]')).toHaveLength(1)
    expect(wrapper.get('[data-test="request-count"]').text()).toContain('1,001')
    expect(wrapper.findAll('thead th').map(cell => cell.text())).not.toContain('admin.profitWorkbench.model')
    await rate(wrapper, 1, '2'); await calculate(wrapper)
    expect(wrapper.get('[data-test="result-revenue"]').text()).toContain('1,000.0000')
    expect(wrapper.get('[data-test="result-cost"]').text()).toContain('700.0000')
    expect(wrapper.get('[data-test="result-profit"]').text()).toContain('300.0000')
    expect(previewProfitRecalculation).not.toHaveBeenCalled(); expect(confirmProfitRecalculation).not.toHaveBeenCalled()
  })
  it('uses separate keys for the same customer in different groups and the ungrouped total', async () => {
    const wrapper = await mountView('reference')
    await wrapper.get('[data-test="scope-user"]').trigger('focus'); await flushPromises(); await wrapper.get('[data-test="select-user"]').trigger('click')
    getProfitRecalculationGroups.mockResolvedValue(details({ items: [detail(1), detail(1, { group_id: 32, group_key: '11:32', group_name: 'Group B' }), detail(1, { group_id: null, group_key: '11:null', group_name: '' })], total: 3 }))
    await query(wrapper)
    const first = wrapper.get('[data-row-id="11:31"]'); const second = wrapper.get('[data-row-id="11:32"]'); const ungrouped = wrapper.get('[data-row-id="11:null"]')
    await first.get('[data-test="row-multiplier"]').setValue('0.5'); await second.get('[data-test="row-multiplier"]').setValue('0.8'); await ungrouped.get('[data-test="row-multiplier"]').setValue('0')
    expect(first.get('[data-test="row-new-cost"]').text()).toContain('70.0000')
    expect(second.get('[data-test="row-new-cost"]').text()).toContain('112.0000')
    expect(ungrouped.get('[data-test="row-new-cost"]').text()).toContain('0.0000')
    await calculate(wrapper); expect(wrapper.get('[data-test="result-cost"]').text()).toContain('182.0000')
    expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
  it.each([
    { items: [detail(1), detail(1)] },
    { items: [detail(1, { group_key: 'not-the-pair' })] },
    { items: [detail(1, { request_count: 0 })] },
    { items: [detail(1, { group_id: 32, group_key: '11:32' })] },
    { page: 2 }
  ])('rejects duplicate, malformed, out-of-scope and wrong-page grouped totals %#', async changes => {
    getProfitRecalculationGroups.mockResolvedValue(details(changes))
    const wrapper = await ready(); expect(wrapper.findAll('[data-test="detail-row"]')).toHaveLength(0)
    expect(wrapper.get('[role="alert"]').text()).toContain('loadDetailsFailed'); expect(previewProfitRecalculation).not.toHaveBeenCalled()
  })
})
