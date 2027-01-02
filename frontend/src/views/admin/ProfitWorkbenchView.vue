<template>
  <AppLayout>
    <div class="space-y-6">
      <header>
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t(mode === 'recalculate' ? 'admin.profitWorkbench.recalculate' : 'admin.profitWorkbench.reference') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t(mode === 'recalculate' ? 'admin.profitWorkbench.recalculateDescription' : 'admin.profitWorkbench.referenceDescription') }}</p>
      </header>
      <ProfitPageNav :active="mode" />

      <form class="card space-y-4 p-4" data-test="scope-form" novalidate @submit.prevent="requestLoad(1)">
        <h2 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.profitWorkbench.scopeTitle') }}</h2>
        <fieldset :disabled="busy" class="grid gap-4 sm:grid-cols-3">
          <div v-if="mode === 'reference'">
            <label class="input-label">{{ t('admin.profitWorkbench.timeRange') }}</label>
            <DateRangePicker v-model:start-date="editableStartDate" v-model:end-date="editableEndDate" @change="changeDates" />
          </div>
          <div v-else class="space-y-3 sm:col-span-3">
            <div class="grid gap-3 sm:grid-cols-3">
              <div>
                <label for="profit-effective-mode" class="input-label">{{ t('admin.profitWorkbench.effectiveMode') }}</label>
                <select id="profit-effective-mode" v-model="editableEffectiveMode" class="input" data-test="effective-mode">
                  <option value="ongoing">{{ t('admin.profitWorkbench.effectiveOngoing') }}</option>
                  <option value="bounded">{{ t('admin.profitWorkbench.effectiveBounded') }}</option>
                </select>
              </div>
              <div>
                <label for="profit-effective-start" class="input-label">{{ t('admin.profitWorkbench.effectiveStart') }}</label>
                <input id="profit-effective-start" v-model="editableEffectiveStart" type="datetime-local" step="1" required class="input" data-test="effective-start" />
              </div>
              <div v-if="effectiveMode === 'bounded'">
                <label for="profit-effective-end" class="input-label">{{ t('admin.profitWorkbench.effectiveEnd') }}</label>
                <input id="profit-effective-end" v-model="editableEffectiveEnd" type="datetime-local" step="1" required class="input" data-test="effective-end" />
              </div>
            </div>
            <p class="text-xs text-gray-500 dark:text-gray-400" data-test="effective-time-hint">{{ t('admin.profitWorkbench.effectiveTimezone') }}: {{ localTimezone }} · {{ t(effectiveMode === 'ongoing' ? 'admin.profitWorkbench.effectiveOngoingHint' : 'admin.profitWorkbench.effectiveBoundedHint') }}</p>
          </div>
          <div>
            <label class="input-label">{{ t('admin.profitWorkbench.group') }}</label>
            <Select v-model="editableGroupId" :options="groupOptions" data-test="scope-group" />
          </div>
          <div class="relative" @focusout="closeUserSearch">
            <label for="profit-scope-user" class="input-label">{{ t('admin.profitWorkbench.customer') }}</label>
            <input id="profit-scope-user" :value="userSearch" type="text" class="input" autocomplete="off" :placeholder="t('admin.profitWorkbench.searchCustomer')" data-test="scope-user" @focus="searchUsers" @input="userInput" />
            <div v-if="showUserResults" class="absolute z-30 mt-1 max-h-56 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800">
              <button type="button" class="w-full px-3 py-2 text-left text-sm text-gray-500 hover:bg-gray-50 dark:hover:bg-dark-700" data-test="all-users" @click="selectUser(null)">{{ t('admin.profitWorkbench.allCustomers') }}</button>
              <button v-for="user in userResults" :key="user.id" type="button" class="w-full truncate px-3 py-2 text-left text-sm text-gray-800 hover:bg-gray-50 dark:text-gray-100 dark:hover:bg-dark-700" data-test="select-user" @click="selectUser(user)">{{ user.email }}</button>
              <p v-if="userSearch && !userResults.length" class="px-3 py-2 text-xs text-gray-500">{{ t('admin.profitWorkbench.noCustomers') }}</p>
            </div>
          </div>
        </fieldset>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.scopeHint') }}</p>
          <button type="submit" class="btn btn-primary" :disabled="busy" data-test="query-details">{{ loading ? t('admin.profitWorkbench.processing') : t('admin.profitWorkbench.queryDetails') }}</button>
        </div>
      </form>

      <p v-if="errorMessage" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/40 dark:bg-red-900/10 dark:text-red-300" data-test="workbench-error">{{ errorMessage }}</p>
      <p v-if="saveNotice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700 dark:border-emerald-900/40 dark:bg-emerald-900/10 dark:text-emerald-300" data-test="save-notice">{{ saveNotice }}</p>

      <section v-if="queried || loading" class="card overflow-hidden" data-test="detail-list">
        <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-4 dark:border-dark-700">
          <div>
            <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('admin.profitWorkbench.detailTitle') }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.detailHint') }}</p>
          </div>
          <span class="text-xs text-gray-500 dark:text-gray-400" data-test="selected-count">{{ t('admin.profitWorkbench.selected') }} {{ selectedIds.length }} / {{ rows.length }}</span>
        </header>
        <div class="overflow-x-auto">
          <table class="min-w-full text-sm">
            <thead class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
                <th class="px-3 py-3">{{ t('admin.profitWorkbench.select') }}</th>
                <th class="px-3 py-3">{{ t('admin.profitWorkbench.customer') }} / {{ t('admin.profitWorkbench.group') }}</th>
                <th class="px-3 py-3">{{ t('admin.profitWorkbench.requestsTime') }}</th>
                <th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.consumption') }}</th>
                <th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.oldCost') }}</th>
                <th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.oldProfit') }}</th>
                <th class="whitespace-nowrap px-3 py-3 text-right" :title="t('admin.profitWorkbench.upstreamBaseHint')">{{ t('admin.profitWorkbench.upstreamBase') }}</th>
                <th class="whitespace-nowrap px-3 py-3 text-right" :title="t('admin.profitWorkbench.oldMultiplierHint')">{{ t('admin.profitWorkbench.oldMultiplier') }}</th>
                <th class="min-w-[150px] px-3 py-3">{{ t('admin.profitWorkbench.newMultiplier') }}</th>
                <th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.newCost') }}</th>
                <th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.newProfit') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 text-gray-700 dark:divide-dark-700 dark:text-gray-200">
              <tr v-if="loading"><td colspan="11" class="px-4 py-10 text-center text-gray-500">{{ t('admin.profitWorkbench.processing') }}</td></tr>
              <tr v-for="row in loading ? [] : rows" :key="row.group_key" :data-row-id="row.group_key" data-test="detail-row" :class="selectedIds.includes(row.group_key) ? 'bg-primary-50/40 dark:bg-primary-900/10' : ''">
                <td class="px-3 py-3"><input type="checkbox" class="rounded border-gray-300 text-primary-600" :checked="selectedIds.includes(row.group_key)" :disabled="busy" :aria-label="`${t('admin.profitWorkbench.select')} ${groupLabel(row)}`" data-test="select-row" @change="selectRow(row.group_key, ($event.target as HTMLInputElement).checked)" /></td>
                <td class="max-w-xs px-3 py-3"><p class="truncate">{{ row.user_email || `#${row.user_id}` }}</p><p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ row.group_name || (row.group_id ? `#${row.group_id}` : t('admin.profitWorkbench.ungrouped')) }}</p></td>
                <td class="whitespace-nowrap px-3 py-3"><span class="font-medium" data-test="request-count">{{ row.request_count.toLocaleString() }} {{ t('admin.profitWorkbench.requests') }}</span><p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ rowDate(row.first_created_at) }}<br />— {{ rowDate(row.last_created_at) }}</p></td>
                <td class="whitespace-nowrap px-3 py-3 text-right tabular-nums">{{ money(row.revenue) }}</td>
                <td class="whitespace-nowrap px-3 py-3 text-right tabular-nums" data-test="old-cost">{{ row.cost_known ? money(row.cost) : '—' }}</td>
                <td class="whitespace-nowrap px-3 py-3 text-right tabular-nums" data-test="old-profit">{{ row.cost_known ? money(row.profit) : '—' }}</td>
                <td class="whitespace-nowrap px-3 py-3 text-right tabular-nums" :title="t('admin.profitWorkbench.upstreamBaseHint')" data-test="upstream-base">{{ row.upstream_base_known ? money(row.upstream_base_cost!) : '—' }}</td>
                <td class="whitespace-nowrap px-3 py-3 text-right tabular-nums" :title="t('admin.profitWorkbench.oldMultiplierHint')">
                  <span data-test="old-multiplier">{{ originalProfitGroupMultiplier(row) === null ? '—' : `${originalProfitGroupMultiplier(row)}×` }}</span>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400" data-test="upstream-rate-source">{{ upstreamRateSource(row) }}</p>
                  <p v-if="(row.upstream_multiplier_count ?? 0) > 1" class="mt-1 text-xs text-amber-600 dark:text-amber-400" data-test="multiple-upstream-rates">{{ t('admin.profitWorkbench.multipleUpstreamRates') }}</p>
                  <p v-if="(row.upstream_multiplier_missing_records ?? 0) > 0 && originalProfitGroupMultiplier(row) !== null" class="mt-1 text-xs text-amber-600 dark:text-amber-400" data-test="partial-unknown-rates">{{ t('admin.profitWorkbench.partialUnknownRates') }}</p>
                </td>
                <td class="px-3 py-3">
                  <label :for="`profit-row-rate-${row.group_key}`" class="sr-only">{{ t('admin.profitWorkbench.multiplier') }} {{ groupLabel(row) }}</label>
                  <input :id="`profit-row-rate-${row.group_key}`" :value="drafts[row.group_key] ?? ''" type="text" inputmode="decimal" maxlength="20" class="input min-w-[130px] tabular-nums" placeholder="—" :disabled="busy" :aria-invalid="!!drafts[row.group_key] && !validMultiplier(drafts[row.group_key]!)" data-test="row-multiplier" @input="editRow(row.group_key, ($event.target as HTMLInputElement).value)" />
                  <p v-if="drafts[row.group_key] && !validMultiplier(drafts[row.group_key]!)" class="mt-1 text-xs text-red-600 dark:text-red-300">{{ t('admin.profitWorkbench.invalidMultiplier') }}</p>
                  <p v-if="row.upstream_base_known !== true" class="mt-1 text-xs text-amber-600 dark:text-amber-400" data-test="unknown-upstream-base">{{ t('admin.profitWorkbench.unknownUpstreamBase') }}</p>
                </td>
                <td class="whitespace-nowrap px-3 py-3 text-right font-medium tabular-nums" data-test="row-new-cost">{{ rowCalculation(row)?.valid ? money(rowCalculation(row)!.cost) : '—' }}</td>
                <td class="whitespace-nowrap px-3 py-3 text-right font-medium tabular-nums" data-test="row-new-profit">{{ rowCalculation(row)?.valid ? money(rowCalculation(row)!.profit) : '—' }}</td>
              </tr>
              <tr v-if="!loading && !rows.length"><td colspan="11" class="px-4 py-10 text-center text-gray-500">{{ t(mode === 'recalculate' ? 'admin.profitWorkbench.noEffectiveRecords' : 'admin.profitWorkbench.noRecords') }}</td></tr>
            </tbody>
          </table>
        </div>
        <footer class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-100 p-4 dark:border-dark-700">
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.totalRecords') }} {{ total.toLocaleString() }} · {{ t('admin.profitWorkbench.page') }} {{ page }} / {{ pageCount }}</span>
          <div class="flex gap-2">
            <button type="button" class="btn btn-secondary" :disabled="busy || page <= 1" data-test="previous-page" @click="requestLoad(page - 1)">{{ t('admin.profitWorkbench.previous') }}</button>
            <button type="button" class="btn btn-secondary" :disabled="busy || page >= pageCount" data-test="next-page" @click="requestLoad(page + 1)">{{ t('admin.profitWorkbench.next') }}</button>
          </div>
        </footer>
      </section>

      <div v-if="rows.length && !loading" class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.onlySelected') }}</p>
        <button type="button" class="btn btn-primary" :disabled="busy || !selectedIds.length || requiresReload" data-test="run-calculation" @click="runCalculation">{{ busy ? t('admin.profitWorkbench.processing') : t(mode === 'recalculate' ? 'admin.profitWorkbench.saveChanges' : 'admin.profitWorkbench.calculate') }}</button>
      </div>

      <section v-if="referenceVisible && calculation.valid" class="space-y-4" data-test="calculation-result">
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('admin.profitWorkbench.referenceResults') }}</h2>
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div v-for="metric in resultMetrics" :key="metric.test" class="card p-4"><p class="text-xs text-gray-500 dark:text-gray-400">{{ metric.label }}</p><p class="mt-2 text-xl font-semibold tabular-nums text-gray-900 dark:text-white" :data-test="metric.test">{{ metric.value }}</p></div>
        </div>
      </section>

      <div v-if="savedScope" class="flex flex-wrap items-center gap-4">
        <button v-if="refreshFailed" type="button" class="btn btn-secondary" :disabled="busy" data-test="refresh-saved" @click="loadDetails(page, true)">{{ t('admin.profitWorkbench.refresh') }}</button>
        <RouterLink :to="overviewLink" class="text-sm font-medium text-primary-600 dark:text-primary-400">{{ t('admin.profitWorkbench.viewOverview') }}</RouterLink>
      </div>

      <BaseDialog :show="confirmOpen" :title="t('admin.profitWorkbench.confirmTitle')" :show-close-button="!saving" :close-on-escape="!saving" :close-on-click-outside="false" @close="closeConfirmation">
        <div class="space-y-4">
          <p class="text-sm leading-6 text-gray-700 dark:text-gray-200" data-test="confirmation-effective-range">{{ confirmationScopeLabel }}</p>
          <p class="text-sm text-gray-700 dark:text-gray-200">{{ t('admin.profitWorkbench.matchedRecords') }}: {{ confirmationRequestCount.toLocaleString() }}</p>
          <ul class="max-h-48 space-y-1 overflow-auto text-xs text-gray-600 dark:text-gray-300" data-test="confirm-row-rates"><li v-for="item in pendingSave?.scope.group_rates ?? []" :key="profitGroupKey(item.user_id, item.group_id)">{{ selectedGroupLabel(item.user_id, item.group_id) }} · {{ item.multiplier }}×</li></ul>
          <p class="text-sm leading-6 text-amber-800 dark:text-amber-200">{{ t('admin.profitWorkbench.confirmWarning') }}</p>
        </div>
        <template #footer><div class="flex justify-end gap-3"><button type="button" class="btn btn-secondary" :disabled="saving" data-test="cancel-confirm" @click="closeConfirmation">{{ t('admin.profitWorkbench.cancel') }}</button><button type="button" class="btn btn-primary" :disabled="saving || !canConfirm" data-test="confirm-save" @click="confirmSave">{{ saving ? t('admin.profitWorkbench.processing') : t('admin.profitWorkbench.save') }}</button></div></template>
      </BaseDialog>
      <BaseDialog :show="discardPage !== null" :title="t('admin.profitWorkbench.discardTitle')" @close="discardPage = null">
        <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('admin.profitWorkbench.discardWarning') }}</p>
        <template #footer><div class="flex justify-end gap-3"><button type="button" class="btn btn-secondary" data-test="cancel-page-change" @click="discardPage = null">{{ t('admin.profitWorkbench.cancel') }}</button><button type="button" class="btn btn-primary" data-test="confirm-page-change" @click="confirmPageChange">{{ t('admin.profitWorkbench.continueQuery') }}</button></div></template>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { adminProfitAPI, type ProfitRecalculationGroup, type ProfitRecalculationGroups, type ProfitRecalculationDetailsFilters, type ProfitCorrectionSaveRequest, type ProfitRecalculationScope } from '@/api/admin/profit'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import ProfitPageNav from '@/components/profit/ProfitPageNav.vue'
import { useAppStore } from '@/stores/app'
import { calculateProfitGroups, originalProfitGroupMultiplier, profitGroupKey } from '@/utils/profitGroupCalculation'

const props = defineProps<{ mode: 'recalculate' | 'reference' }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const dateString = (date: Date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
const today = new Date()
const start = new Date(today)
start.setDate(start.getDate() - 29)
const startDate = ref(dateString(start))
const endDate = ref(dateString(today))
const localTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone
const effectiveMode = ref<'ongoing' | 'bounded'>('ongoing')
const effectiveStart = ref(`${dateString(start)}T00:00:00`)
const tomorrow = new Date(today)
tomorrow.setDate(tomorrow.getDate() + 1)
const effectiveEnd = ref(`${dateString(tomorrow)}T00:00:00`)
const groupId = ref<number | null>(null)
const groups = ref<Array<{ id: number; name: string }>>([])
type Customer = { id: number; email: string }
const selectedUser = ref<Customer | null>(null)
const userSearch = ref('')
const userResults = ref<Customer[]>([])
const showUserResults = ref(false)
const rows = ref<ProfitRecalculationGroup[]>([])
const page = ref(1)
const total = ref(0)
const pageSize = 20
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize)))
const queried = ref(false)
const drafts = ref<Record<string, string>>({})
const selectedIds = ref<string[]>([])
const pendingSave = ref<ProfitCorrectionSaveRequest | null>(null)
const requiresReload = ref(false)
const savedScope = ref<ProfitRecalculationScope | null>(null)
const loading = ref(false)
const saving = ref(false)
const busy = computed(() => loading.value || saving.value)
const confirmOpen = ref(false)
const discardPage = ref<number | null>(null)
const referenceVisible = ref(false)
const errorMessage = ref('')
const saveNotice = ref('')
const refreshFailed = ref(false)
let sequence = 0
let searchSequence = 0
let disposed = false
let searchTimer: ReturnType<typeof setTimeout> | undefined
const scope = computed<ProfitRecalculationDetailsFilters>(() => ({ ...(props.mode === 'reference' ? { start_date: startDate.value, end_date: endDate.value } : { start_at: localTimestamp(effectiveStart.value) ?? '', ongoing: effectiveMode.value === 'ongoing', ...(effectiveMode.value === 'bounded' ? { end_at: localTimestamp(effectiveEnd.value) ?? '' } : {}) }), timezone: localTimezone, ...(selectedUser.value ? { user_id: selectedUser.value.id } : {}), ...(groupId.value ? { group_id: groupId.value } : {}) }))
const scopeKey = computed(() => JSON.stringify([props.mode, scope.value, effectiveStart.value, effectiveEnd.value, userSearch.value]))
const groupOptions = computed(() => [{ value: null, label: t('admin.profitWorkbench.allGroups') }, ...groups.value.map(group => ({ value: group.id, label: group.name }))])
const selectedEdits = computed(() => Object.fromEntries(selectedIds.value.map(id => [id, drafts.value[id] ?? ''])))
const calculation = computed(() => calculateProfitGroups(rows.value, selectedEdits.value))
const hasDrafts = computed(() => selectedIds.value.length > 0 || Object.values(drafts.value).some(value => value.trim() !== ''))
const editableStartDate = computed({ get: () => startDate.value, set: (value: string) => { if (!saving.value) startDate.value = value } })
const editableEndDate = computed({ get: () => endDate.value, set: (value: string) => { if (!saving.value) endDate.value = value } })
const editableEffectiveMode = computed({ get: () => effectiveMode.value, set: (value: 'ongoing' | 'bounded') => { if (!saving.value) effectiveMode.value = value } })
const editableEffectiveStart = computed({ get: () => effectiveStart.value, set: (value: string) => { if (!saving.value) effectiveStart.value = value } })
const editableEffectiveEnd = computed({ get: () => effectiveEnd.value, set: (value: string) => { if (!saving.value) effectiveEnd.value = value } })
const editableGroupId = computed({ get: () => groupId.value, set: (value: number | null) => { if (!saving.value) groupId.value = value } })
const canConfirm = computed(() => !!pendingSave.value && !requiresReload.value && calculation.value.valid && selectedIds.value.length > 0)
const confirmationRequestCount = computed(() => pendingSave.value?.expected_groups.reduce((sum, item) => sum + item.request_count, 0) ?? 0)
const confirmationScopeLabel = computed(() => {
  const chosen = pendingSave.value?.scope
  if (!chosen) return ''
  const group = chosen.group_id ? groups.value.find(item => item.id === chosen.group_id)?.name ?? `#${chosen.group_id}` : t('admin.profitWorkbench.allGroups')
  const user = chosen.user_id ? selectedUser.value?.email ?? `#${chosen.user_id}` : t('admin.profitWorkbench.allCustomers')
  const interval = chosen.start_at ? `${rowDate(chosen.start_at)} — ${chosen.ongoing ? t('admin.profitWorkbench.effectiveForever') : `${rowDate(chosen.end_at ?? '')} (${t('admin.profitWorkbench.effectiveEndExclusive')})`}` : `${chosen.start_date} — ${chosen.end_date}`
  return `${interval} · ${localTimezone} · ${group} · ${user}`
})
const overviewLink = computed(() => ({ path: '/admin/profit-analysis', query: savedScope.value ? { start_date: savedScope.value.start_at ? dateString(new Date(savedScope.value.start_at)) : savedScope.value.start_date, end_date: savedScope.value.start_at ? dateString(savedScope.value.ongoing ? new Date() : new Date(Date.parse(savedScope.value.end_at ?? '') - 1)) : savedScope.value.end_date, ...(savedScope.value.group_id ? { group_id: String(savedScope.value.group_id) } : {}), ...(savedScope.value.user_id ? { user_id: String(savedScope.value.user_id) } : {}) } : {} }))
const resultMetrics = computed(() => [
  { label: t('admin.profitWorkbench.consumption'), value: money(calculation.value.revenue), test: 'result-revenue' },
  { label: t('admin.profitWorkbench.cost'), value: money(calculation.value.cost), test: 'result-cost' },
  { label: t('admin.profitWorkbench.profit'), value: money(calculation.value.profit), test: 'result-profit' },
  { label: t('admin.profitWorkbench.margin'), value: calculation.value.margin === null ? '—' : `${(calculation.value.margin * 100).toFixed(2)}%`, test: 'result-margin' }
])
watch(scopeKey, () => {
  sequence++
  clearDrafts()
  rows.value = []
  total.value = 0
  page.value = 1
  queried.value = false
  savedScope.value = null
  discardPage.value = null
  errorMessage.value = ''
  saveNotice.value = ''
  refreshFailed.value = false
  loading.value = false
}, { flush: 'sync' })

function money(value: number) { return new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', minimumFractionDigits: 4, maximumFractionDigits: 6 }).format(value) }
function rowDate(value: string) { const date = new Date(value); return Number.isFinite(date.getTime()) ? date.toLocaleString(locale.value) : value }
function groupLabel(row: ProfitRecalculationGroup) { return `${row.user_email || `#${row.user_id}`} / ${row.group_name || (row.group_id ? `#${row.group_id}` : t('admin.profitWorkbench.ungrouped'))}` }
function upstreamRateSource(row: ProfitRecalculationGroup) { return t(`admin.profitWorkbench.${row.upstream_rate_source === 'override' ? 'upstreamRateCorrected' : row.upstream_rate_source === 'account' ? 'upstreamRateAccount' : row.upstream_rate_source === 'mixed' ? 'upstreamRateMixed' : 'upstreamRateUnknown'}`) }
function selectedGroupLabel(userId: number, groupId: number | null) { const row = rows.value.find(item => item.group_key === profitGroupKey(userId, groupId)); return row ? groupLabel(row) : `#${userId} / ${groupId === null ? t('admin.profitWorkbench.ungrouped') : `#${groupId}`}` }
function validDate(value: string) { if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value < '0001-01-01') return false; const date = new Date(`${value}T00:00:00Z`); return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value }
function localTimestamp(value: string): string | null {
  // Native inputs may serialize an exact second as :ss.000. Never round a
  // nonzero fraction silently, but accept this equivalent whole-second form.
  const wholeSecond = value.replace(/\.0{1,3}$/, '')
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2})?$/.test(wholeSecond) || wholeSecond < '0001-01-01') return null
  const normalized = wholeSecond.length === 16 ? `${wholeSecond}:00` : wholeSecond
  const date = new Date(normalized)
  if (!Number.isFinite(date.getTime())) return null
  const actual = `${dateString(date)}T${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}:${String(date.getSeconds()).padStart(2, '0')}`
  return actual === normalized ? date.toISOString().replace('.000Z', 'Z') : null
}
function validMultiplier(value: string) { const raw = value.trim(); return /^\d+(?:\.\d{1,6})?$/.test(raw) && raw.length <= 20 && Number.isFinite(Number(raw)) && Number(raw) <= 1000000 }
function validateScope() {
  if (userSearch.value.trim() && !selectedUser.value) return t('admin.profitWorkbench.selectCustomer')
  if (!scope.value.group_id && !scope.value.user_id) return t('admin.profitWorkbench.invalidScope')
  if (props.mode === 'recalculate') {
    const from = localTimestamp(effectiveStart.value)
    const to = effectiveMode.value === 'bounded' ? localTimestamp(effectiveEnd.value) : null
    if (!from || (effectiveMode.value === 'bounded' && (!to || Date.parse(from) >= Date.parse(to)))) return t('admin.profitWorkbench.invalidEffectiveTime')
  } else if (!validDate(startDate.value) || !validDate(endDate.value) || startDate.value > endDate.value || (Date.parse(`${endDate.value}T00:00:00Z`) - Date.parse(`${startDate.value}T00:00:00Z`)) / 86400000 >= 366) return t('admin.profitWorkbench.invalidDate')
  return ''
}
function changeDates(range: { startDate: string; endDate: string }) { if (saving.value) return; startDate.value = range.startDate; endDate.value = range.endDate }
function invalidateCalculation() { pendingSave.value = null; confirmOpen.value = false; referenceVisible.value = false; errorMessage.value = requiresReload.value ? t('admin.profitWorkbench.staleData') : ''; saveNotice.value = '' }
function clearDrafts() { drafts.value = {}; selectedIds.value = []; requiresReload.value = false; invalidateCalculation() }
function editRow(id: string, value: string) {
  if (busy.value) return
  drafts.value = { ...drafts.value, [id]: value }
  if (!value.trim()) selectedIds.value = selectedIds.value.filter(item => item !== id)
  else if (!selectedIds.value.includes(id)) selectedIds.value.push(id)
  invalidateCalculation()
}
function selectRow(id: string, selected: boolean) { if (busy.value) return; selectedIds.value = selected ? [...new Set([...selectedIds.value, id])] : selectedIds.value.filter(item => item !== id); invalidateCalculation() }
function rowCalculation(row: ProfitRecalculationGroup) { return selectedIds.value.includes(row.group_key) ? calculateProfitGroups([row], { [row.group_key]: drafts.value[row.group_key] ?? '' }) : null }
function validDetails(response: ProfitRecalculationGroups, expectedPage: number) {
  if (!Array.isArray(response.items) || !Number.isSafeInteger(response.total) || response.total < response.items.length || response.page !== expectedPage || response.page_size !== pageSize || response.items.length > pageSize) return false
  const ids = new Set<string>()
  return response.items.every(row => {
    if (!Number.isSafeInteger(row.user_id) || row.user_id <= 0 || (row.group_id !== null && (!Number.isSafeInteger(row.group_id) || row.group_id <= 0)) || row.group_key !== profitGroupKey(row.user_id, row.group_id) || ids.has(row.group_key) || !Number.isSafeInteger(row.request_count) || row.request_count <= 0 || !Number.isFinite(row.revenue) || row.revenue < 0 || !Number.isFinite(row.cost) || row.cost < 0 || !Number.isFinite(row.profit) || typeof row.cost_known !== 'boolean') return false
    if ((scope.value.user_id && row.user_id !== scope.value.user_id) || (scope.value.group_id && row.group_id !== scope.value.group_id) || !Number.isFinite(Date.parse(row.first_created_at)) || !Number.isFinite(Date.parse(row.last_created_at)) || Date.parse(row.first_created_at) > Date.parse(row.last_created_at)) return false
    const check = calculateProfitGroups([row], { [row.group_key]: '0' })
    // Unknown historical bases must remain visible for review, but can never
    // fall back to multiplying customer revenue or be selected for repricing.
    if (!check.valid && check.error !== 'basis') return false
    ids.add(row.group_key)
    return true
  })
}
function requestLoad(nextPage: number) {
  if (busy.value || disposed) return
  errorMessage.value = validateScope()
  if (errorMessage.value) return
  if (hasDrafts.value) { discardPage.value = nextPage; return }
  void loadDetails(nextPage)
}
function confirmPageChange() { if (busy.value) return; const nextPage = discardPage.value; discardPage.value = null; if (nextPage !== null) void loadDetails(nextPage) }
async function loadDetails(nextPage: number, afterSave = false) {
  if (disposed) return
  const current = ++sequence
  const input = { ...scope.value, page: nextPage, page_size: pageSize }
  clearDrafts()
  rows.value = []
  errorMessage.value = ''
  if (!afterSave) { savedScope.value = null; saveNotice.value = '' }
  loading.value = true
  queried.value = true
  try {
    const response = await adminProfitAPI.getProfitRecalculationGroups(input)
    if (disposed || current !== sequence) return
    if (!validDetails(response, nextPage)) throw new Error('Invalid details response')
    rows.value = response.items
    total.value = response.total
    page.value = response.page
    refreshFailed.value = false
    if (afterSave) saveNotice.value = t('admin.profitWorkbench.saved')
  } catch {
    if (!disposed && current === sequence) {
      rows.value = []
      total.value = 0
      if (afterSave) { refreshFailed.value = true; saveNotice.value = t('admin.profitWorkbench.savedRefreshFailed') }
      else errorMessage.value = t('admin.profitWorkbench.loadDetailsFailed')
    }
  } finally { if (!disposed && current === sequence) loading.value = false }
}
function userInput(event: Event) { if (saving.value) return; selectedUser.value = null; userSearch.value = (event.target as HTMLInputElement).value; searchSequence++; if (searchTimer) clearTimeout(searchTimer); searchTimer = setTimeout(searchUsers, 250) }
async function searchUsers() {
  const current = ++searchSequence
  showUserResults.value = true
  try { const users = await adminAPI.usage.searchUsers(userSearch.value); if (!disposed && current === searchSequence) userResults.value = users.map(user => ({ id: user.id, email: user.email })) }
  catch { if (!disposed && current === searchSequence) { userResults.value = []; appStore.showError(t('admin.profitWorkbench.searchFailed')) } }
}
function selectUser(user: Customer | null) { if (saving.value) return; searchSequence++; if (searchTimer) clearTimeout(searchTimer); selectedUser.value = user; userSearch.value = user?.email ?? ''; showUserResults.value = false }
function closeUserSearch(event: FocusEvent) { if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) showUserResults.value = false }
function newRequestId() {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID()
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6]! & 0x0f) | 0x40
  bytes[8] = (bytes[8]! & 0x3f) | 0x80
  const hex = Array.from(bytes, value => value.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}
function exactAmount(value: unknown): value is string { return typeof value === 'string' && value.length <= 120 && /^\d+(?:\.\d+)?$/.test(value) }
function runCalculation() {
  if (busy.value || disposed) return
  errorMessage.value = validateScope()
  if (errorMessage.value) return
  if (requiresReload.value) { errorMessage.value = t('admin.profitWorkbench.staleData'); return }
  if (!selectedIds.value.length || !calculation.value.valid) { errorMessage.value = t(calculation.value.error === 'basis' ? 'admin.profitWorkbench.unknownUpstreamBase' : 'admin.profitWorkbench.invalidSelectedRows'); return }
  if (props.mode === 'reference') { referenceVisible.value = true; return }
  if (!pendingSave.value) {
    const selected = rows.value.filter(row => selectedIds.value.includes(row.group_key))
    if (selected.some(row => !Number.isSafeInteger(row.snapshot_max_id) || row.snapshot_max_id! <= 0 || !exactAmount(row.revenue_exact) || !exactAmount(row.upstream_base_cost_exact) || !exactAmount(row.cost_exact))) {
      errorMessage.value = t('admin.profitWorkbench.snapshotUnavailable')
      return
    }
    try {
      pendingSave.value = {
        request_id: newRequestId(),
        scope: { ...scope.value, rate_basis: 'upstream', group_rates: calculation.value.items.map(item => ({ user_id: item.user_id, group_id: item.group_id, multiplier: item.multiplier })) },
        expected_groups: selected.map(row => ({ user_id: row.user_id, group_id: row.group_id, snapshot_max_id: row.snapshot_max_id!, request_count: row.request_count, revenue: row.revenue_exact!, base_cost: row.upstream_base_cost_exact!, cost: row.cost_exact! }))
      }
    } catch { errorMessage.value = t('admin.profitWorkbench.saveFailed'); return }
  }
  confirmOpen.value = true
}
function closeConfirmation() { if (!saving.value) confirmOpen.value = false }
function errorReason(error: unknown) {
  if (!error || typeof error !== 'object') return ''
  const value = error as { code?: unknown; reason?: unknown }
  return typeof value.reason === 'string' ? value.reason : typeof value.code === 'string' ? value.code : ''
}
function conflict(error: unknown) { if (!error || typeof error !== 'object') return false; const value = error as { status?: number; code?: number | string; response?: { status?: number } }; return value.status === 409 || value.code === 409 || value.response?.status === 409 || /EXPIRED|STALE|CONFLICT/.test(errorReason(error)) }
async function confirmSave() {
  if (!confirmOpen.value || !canConfirm.value || busy.value || !pendingSave.value || disposed) return
  const current = sequence
  const input = pendingSave.value
  saving.value = true
  errorMessage.value = ''
  try {
    await adminProfitAPI.saveProfitCorrections(input)
    if (disposed || current !== sequence) return
    pendingSave.value = null
    confirmOpen.value = false
    savedScope.value = input.scope
    saveNotice.value = t('admin.profitWorkbench.savedLoading')
    appStore.showSuccess(t('admin.profitWorkbench.savedLoading'))
    await loadDetails(page.value, true)
  } catch (error) {
    if (disposed || current !== sequence) return
    confirmOpen.value = false
    if (conflict(error)) { pendingSave.value = null; requiresReload.value = true; errorMessage.value = t('admin.profitWorkbench.staleData') }
    else if (/UNKNOWN.*BASE|BASE.*UNKNOWN/.test(errorReason(error))) { pendingSave.value = null; requiresReload.value = true; errorMessage.value = t('admin.profitWorkbench.unknownUpstreamBase') }
    else errorMessage.value = t('admin.profitWorkbench.saveFailed')
  } finally { if (!disposed) saving.value = false }
}
onMounted(async () => { try { const response = await adminAPI.groups.getAllIncludingInactive(); if (!disposed) groups.value = response.map(group => ({ id: group.id, name: group.name })) } catch { if (!disposed) appStore.showError(t('admin.profitWorkbench.loadGroupsFailed')) } })
onBeforeUnmount(() => { disposed = true; sequence++; searchSequence++; if (searchTimer) clearTimeout(searchTimer) })
</script>
