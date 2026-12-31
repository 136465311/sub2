<template>
  <AppLayout>
    <div class="space-y-6">
      <header>
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t(mode === 'recalculate' ? 'admin.profitWorkbench.recalculate' : 'admin.profitWorkbench.reference') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t(mode === 'recalculate' ? 'admin.profitWorkbench.recalculateDescription' : 'admin.profitWorkbench.referenceDescription') }}</p>
      </header>
      <ProfitPageNav :active="mode" />

      <form class="card space-y-4 p-4" data-test="scope-form" novalidate @submit.prevent="runCalculation">
        <h2 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.profitWorkbench.scopeTitle') }}</h2>
        <fieldset :disabled="busy" class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div>
            <label class="input-label">{{ t('admin.profitWorkbench.timeRange') }}</label>
            <DateRangePicker v-model:start-date="startDate" v-model:end-date="endDate" @change="changeDates" />
          </div>
          <div>
            <label class="input-label">{{ t('admin.profitWorkbench.group') }}</label>
            <Select v-model="groupId" :options="groupOptions" data-test="scope-group" />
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
          <div>
            <label for="profit-scope-multiplier" class="input-label">{{ t('admin.profitWorkbench.multiplier') }}</label>
            <input id="profit-scope-multiplier" v-model="multiplier" type="text" inputmode="decimal" maxlength="20" class="input" placeholder="0.600000" data-test="scope-multiplier" />
          </div>
        </fieldset>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.scopeHint') }}</p>
          <button type="submit" class="btn btn-primary" :disabled="busy" data-test="run-calculation">{{ busy ? t('admin.profitWorkbench.processing') : t(mode === 'recalculate' ? 'admin.profitWorkbench.preview' : 'admin.profitWorkbench.calculate') }}</button>
        </div>
      </form>

      <p v-if="errorMessage" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/40 dark:bg-red-900/10 dark:text-red-300" data-test="workbench-error">{{ errorMessage }}</p>
      <p v-if="saveNotice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700 dark:border-emerald-900/40 dark:bg-emerald-900/10 dark:text-emerald-300" data-test="save-notice">{{ saveNotice }}</p>

      <section v-if="preview && mode === 'recalculate'" class="card space-y-4 p-4" data-test="recalculation-preview">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('admin.profitWorkbench.previewTitle') }}</h2>
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.expires') }} {{ expiryLabel }}</span>
        </div>
        <p class="text-sm leading-6 text-gray-600 dark:text-gray-300" data-test="preview-scope">{{ previewScopeLabel }}</p>
        <div class="flex flex-wrap gap-x-6 gap-y-2 text-sm text-gray-700 dark:text-gray-200">
          <span>{{ t('admin.profitWorkbench.matchedRecords') }} <strong data-test="matched-records">{{ preview.matched_records.toLocaleString() }}</strong></span>
          <span>{{ t('admin.profitWorkbench.consumption') }} <strong>{{ money(preview.revenue) }}</strong></span>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitWorkbench.previewHint') }}</p>
        <p v-if="preview.unknown_cost_records" role="alert" class="rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-900/20 dark:text-amber-200" data-test="unknown-cost">{{ t('admin.profitWorkbench.unknownCost') }} ({{ preview.unknown_cost_records }})</p>
        <div class="overflow-x-auto">
          <table class="min-w-full text-sm">
            <thead class="bg-gray-50 text-left text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400"><tr><th class="px-3 py-3">{{ t('admin.profitWorkbench.field') }}</th><th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.before') }}</th><th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.after') }}</th><th class="px-3 py-3 text-right">{{ t('admin.profitWorkbench.difference') }}</th></tr></thead>
            <tbody class="divide-y divide-gray-100 text-gray-700 dark:divide-dark-700 dark:text-gray-200">
              <tr><td class="px-3 py-3">{{ t('admin.profitWorkbench.cost') }}</td><td class="px-3 py-3 text-right tabular-nums">{{ money(preview.old_cost) }}</td><td class="px-3 py-3 text-right font-semibold tabular-nums" data-test="preview-cost">{{ money(preview.new_cost) }}</td><td class="px-3 py-3 text-right tabular-nums">{{ money(preview.cost_delta) }}</td></tr>
              <tr><td class="px-3 py-3">{{ t('admin.profitWorkbench.profit') }}</td><td class="px-3 py-3 text-right tabular-nums">{{ money(preview.old_profit) }}</td><td class="px-3 py-3 text-right font-semibold tabular-nums" data-test="preview-profit">{{ money(preview.new_profit) }}</td><td class="px-3 py-3 text-right tabular-nums">{{ money(preview.profit_delta) }}</td></tr>
            </tbody>
          </table>
        </div>
        <p v-if="expired" role="alert" class="text-sm text-amber-700 dark:text-amber-300">{{ t('admin.profitWorkbench.expired') }}</p>
        <p v-if="!preview.matched_records" class="text-sm text-gray-500">{{ t('admin.profitWorkbench.noRecords') }}</p>
        <div class="flex justify-end"><button type="button" class="btn btn-primary" :disabled="!canConfirm || busy" data-test="open-confirm" @click="openConfirmation">{{ t('admin.profitWorkbench.confirmSave') }}</button></div>
      </section>

      <section v-if="result" class="space-y-4" data-test="calculation-result">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="font-semibold text-gray-900 dark:text-white">{{ t(mode === 'reference' ? 'admin.profitWorkbench.referenceResults' : 'admin.profitWorkbench.actualResults') }}</h2>
          <RouterLink v-if="mode === 'recalculate'" :to="overviewLink" class="text-sm font-medium text-primary-600 dark:text-primary-400">{{ t('admin.profitWorkbench.viewOverview') }}</RouterLink>
        </div>
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div v-for="metric in resultMetrics" :key="metric.test" class="card p-4">
            <p class="text-xs text-gray-500 dark:text-gray-400">{{ metric.label }}</p>
            <p class="mt-2 text-xl font-semibold tabular-nums text-gray-900 dark:text-white" :data-test="metric.test">{{ metric.value }}</p>
          </div>
        </div>
      </section>
      <button v-if="savedScope && refreshFailed" type="button" class="btn btn-secondary" :disabled="busy" data-test="refresh-saved" @click="refreshSavedResult">{{ t('admin.profitWorkbench.refresh') }}</button>

      <BaseDialog :show="confirmOpen" :title="t('admin.profitWorkbench.confirmTitle')" :show-close-button="!saving" :close-on-escape="!saving" :close-on-click-outside="false" @close="closeConfirmation">
        <div class="space-y-4">
          <p class="text-sm leading-6 text-gray-700 dark:text-gray-200">{{ previewScopeLabel }}</p>
          <p class="text-sm text-gray-700 dark:text-gray-200">{{ t('admin.profitWorkbench.matchedRecords') }}: {{ preview?.matched_records ?? 0 }}</p>
          <p class="text-sm leading-6 text-amber-800 dark:text-amber-200">{{ t('admin.profitWorkbench.confirmWarning') }}</p>
        </div>
        <template #footer>
          <div class="flex justify-end gap-3">
            <button type="button" class="btn btn-secondary" :disabled="saving" data-test="cancel-confirm" @click="closeConfirmation">{{ t('admin.profitWorkbench.cancel') }}</button>
            <button type="button" class="btn btn-primary" :disabled="saving || !canConfirm" data-test="confirm-save" @click="confirmSave">{{ saving ? t('admin.profitWorkbench.processing') : t('admin.profitWorkbench.save') }}</button>
          </div>
        </template>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { adminProfitAPI, type ProfitAnalysisFilters, type ProfitAnalysisReport, type ProfitRecalculationPreview, type ProfitRecalculationScope } from '@/api/admin/profit'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import ProfitPageNav from '@/components/profit/ProfitPageNav.vue'
import { useAppStore } from '@/stores/app'
import { deriveMultiplierReport } from '@/utils/profitMultiplier'

const props = defineProps<{ mode: 'recalculate' | 'reference' }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const dateString = (date: Date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
const today = new Date()
const start = new Date(today)
start.setDate(start.getDate() - 29)
const startDate = ref(dateString(start))
const endDate = ref(dateString(today))
const groupId = ref<number | null>(null)
const groups = ref<Array<{ id: number; name: string }>>([])
type Customer = { id: number; email: string }
const selectedUser = ref<Customer | null>(null)
const userSearch = ref('')
const userResults = ref<Customer[]>([])
const showUserResults = ref(false)
const multiplier = ref('')
const preview = ref<ProfitRecalculationPreview | null>(null)
const result = ref<ProfitAnalysisReport | null>(null)
const savedScope = ref<ProfitRecalculationScope | null>(null)
const pending = ref(false)
const saving = ref(false)
const confirmOpen = ref(false)
const errorMessage = ref('')
const saveNotice = ref('')
const refreshFailed = ref(false)
const now = ref(Date.now())
const busy = computed(() => pending.value || saving.value)
let sequence = 0
let searchSequence = 0
let disposed = false
let searchTimer: ReturnType<typeof setTimeout> | undefined
let clockTimer: ReturnType<typeof setInterval> | undefined
const scope = computed<ProfitRecalculationScope>(() => ({
  start_date: startDate.value, end_date: endDate.value, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  ...(selectedUser.value ? { user_id: selectedUser.value.id } : {}),
  ...(groupId.value ? { group_id: groupId.value } : {}), multiplier: multiplier.value.trim()
}))
const scopeKey = computed(() => JSON.stringify([props.mode, scope.value, userSearch.value]))
const groupOptions = computed(() => [{ value: null, label: t('admin.profitWorkbench.allGroups') }, ...groups.value.map(group => ({ value: group.id, label: group.name }))])
const expired = computed(() => !!preview.value && (!Number.isFinite(Date.parse(preview.value.expires_at)) || Date.parse(preview.value.expires_at) <= now.value))
const canConfirm = computed(() => !!preview.value && preview.value.matched_records > 0 && !preview.value.confirmed && !expired.value)
const expiryLabel = computed(() => preview.value ? new Date(preview.value.expires_at).toLocaleString(locale.value) : '')
const previewScopeLabel = computed(() => {
  const chosen = preview.value?.scope
  if (!chosen) return ''
  const group = chosen.group_id ? groups.value.find(item => item.id === chosen.group_id)?.name ?? `#${chosen.group_id}` : t('admin.profitWorkbench.allGroups')
  const user = chosen.user_id ? selectedUser.value?.email ?? `#${chosen.user_id}` : t('admin.profitWorkbench.allCustomers')
  return `${chosen.start_date} — ${chosen.end_date} · ${group} · ${user} · ${chosen.multiplier}×`
})
const overviewLink = computed(() => ({ path: '/admin/profit-analysis', query: savedScope.value ? {
  start_date: savedScope.value.start_date, end_date: savedScope.value.end_date,
  ...(savedScope.value.group_id ? { group_id: String(savedScope.value.group_id) } : {}),
  ...(savedScope.value.user_id ? { user_id: String(savedScope.value.user_id) } : {})
} : {} }))
const resultMetrics = computed(() => {
  const summary = result.value?.summary
  if (!summary) return []
  return [
    { label: t('admin.profitWorkbench.consumption'), value: money(summary.revenue), test: 'result-revenue' },
    { label: t('admin.profitWorkbench.cost'), value: money(summary.estimated_cost), test: 'result-cost' },
    { label: t('admin.profitWorkbench.profit'), value: money(summary.profit), test: 'result-profit' },
    { label: t('admin.profitWorkbench.margin'), value: summary.revenue > 0 ? `${(summary.margin * 100).toFixed(2)}%` : '—', test: 'result-margin' }
  ]
})

watch(scopeKey, () => {
  sequence++
  preview.value = null
  result.value = null
  savedScope.value = null
  confirmOpen.value = false
  errorMessage.value = ''
  saveNotice.value = ''
  refreshFailed.value = false
  pending.value = false
}, { flush: 'sync' })

function money(value: number) {
  return new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', minimumFractionDigits: 4, maximumFractionDigits: 6 }).format(value)
}
function validDate(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value < '0001-01-01') return false
  const date = new Date(`${value}T00:00:00Z`)
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value
}
function validateScope() {
  if (userSearch.value.trim() && !selectedUser.value) return t('admin.profitWorkbench.selectCustomer')
  if (!scope.value.group_id && !scope.value.user_id) return t('admin.profitWorkbench.invalidScope')
  if (!validDate(startDate.value) || !validDate(endDate.value) || startDate.value > endDate.value || (Date.parse(`${endDate.value}T00:00:00Z`) - Date.parse(`${startDate.value}T00:00:00Z`)) / 86400000 >= 366) return t('admin.profitWorkbench.invalidDate')
  const raw = multiplier.value.trim()
  if (!/^\d+(?:\.\d{1,6})?$/.test(raw) || !Number.isFinite(Number(raw)) || Number(raw) > 1000000) return t('admin.profitWorkbench.invalidMultiplier')
  return ''
}
function changeDates(range: { startDate: string; endDate: string }) {
  startDate.value = range.startDate
  endDate.value = range.endDate
}
function reportFilters(input: ProfitRecalculationScope): ProfitAnalysisFilters {
  return { start_date: input.start_date, end_date: input.end_date, timezone: input.timezone, user_id: input.user_id, group_id: input.group_id }
}
function userInput(event: Event) {
  selectedUser.value = null
  userSearch.value = (event.target as HTMLInputElement).value
  searchSequence++
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(searchUsers, 250)
}
async function searchUsers() {
  const current = ++searchSequence
  showUserResults.value = true
  try {
    const users = await adminAPI.usage.searchUsers(userSearch.value)
    if (!disposed && current === searchSequence) userResults.value = users.map(user => ({ id: user.id, email: user.email }))
  } catch {
    if (!disposed && current === searchSequence) {
      userResults.value = []
      appStore.showError(t('admin.profitWorkbench.searchFailed'))
    }
  }
}
function selectUser(user: Customer | null) {
  searchSequence++
  if (searchTimer) clearTimeout(searchTimer)
  selectedUser.value = user
  userSearch.value = user?.email ?? ''
  showUserResults.value = false
}
function closeUserSearch(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) showUserResults.value = false
}
async function runCalculation() {
  if (busy.value || disposed) return
  errorMessage.value = validateScope()
  if (errorMessage.value) return
  const current = ++sequence
  const input = { ...scope.value }
  preview.value = null
  result.value = null
  savedScope.value = null
  saveNotice.value = ''
  pending.value = true
  try {
    if (props.mode === 'recalculate') {
      const response = await adminProfitAPI.previewProfitRecalculation(input)
      if (!disposed && current === sequence) preview.value = response
    } else {
      const response = await adminProfitAPI.getProfitAnalysis(reportFilters(input))
      if (!disposed && current === sequence) result.value = deriveMultiplierReport(response, [{ id: 'reference', startDate: input.start_date, endDate: input.end_date, multiplier: input.multiplier }]).report
    }
  } catch {
    if (!disposed && current === sequence) errorMessage.value = t(props.mode === 'recalculate' ? 'admin.profitWorkbench.previewFailed' : 'admin.profitWorkbench.calculationFailed')
  } finally {
    if (!disposed && current === sequence) pending.value = false
  }
}
function openConfirmation() {
  now.value = Date.now()
  if (!canConfirm.value || busy.value) return
  confirmOpen.value = true
}
function closeConfirmation() {
  if (!saving.value) confirmOpen.value = false
}
function conflict(error: unknown) {
  if (!error || typeof error !== 'object') return false
  const value = error as { status?: number; code?: number | string; reason?: string; response?: { status?: number } }
  return value.status === 409 || value.code === 409 || value.response?.status === 409 || /EXPIRED|STALE|CONFLICT/.test(value.reason ?? '')
}
async function confirmSave() {
  now.value = Date.now()
  if (!confirmOpen.value || !canConfirm.value || busy.value || !preview.value || disposed) return
  const current = sequence
  const id = preview.value.id
  const input = { ...preview.value.scope }
  saving.value = true
  errorMessage.value = ''
  try {
    await adminProfitAPI.confirmProfitRecalculation(id)
    if (disposed || current !== sequence) return
    preview.value = null
    confirmOpen.value = false
    savedScope.value = input
    saveNotice.value = t('admin.profitWorkbench.saved')
    appStore.showSuccess(t('admin.profitWorkbench.saved'))
    await refreshSavedResult()
  } catch (error) {
    if (disposed || current !== sequence) return
    confirmOpen.value = false
    if (conflict(error)) {
      preview.value = null
      errorMessage.value = t('admin.profitWorkbench.stalePreview')
    } else {
      errorMessage.value = t('admin.profitWorkbench.saveFailed')
    }
  } finally {
    if (!disposed) saving.value = false
  }
}
async function refreshSavedResult() {
  if (!savedScope.value || disposed) return
  const current = sequence
  const input = { ...savedScope.value }
  pending.value = true
  try {
    const response = await adminProfitAPI.getProfitAnalysis(reportFilters(input))
    if (!disposed && current === sequence) {
      result.value = response
      refreshFailed.value = false
      saveNotice.value = t('admin.profitWorkbench.saved')
    }
  } catch {
    if (!disposed && current === sequence) {
      refreshFailed.value = true
      saveNotice.value = t('admin.profitWorkbench.savedRefreshFailed')
    }
  } finally {
    if (!disposed && current === sequence) pending.value = false
  }
}

onMounted(async () => {
  clockTimer = setInterval(() => { now.value = Date.now() }, 1000)
  try {
    const response = await adminAPI.groups.getAllIncludingInactive()
    if (!disposed) groups.value = response.map(group => ({ id: group.id, name: group.name }))
  } catch {
    if (!disposed) appStore.showError(t('admin.profitWorkbench.loadGroupsFailed'))
  }
})
onBeforeUnmount(() => {
  disposed = true
  sequence++
  searchSequence++
  if (clockTimer) clearInterval(clockTimer)
  if (searchTimer) clearTimeout(searchTimer)
})
</script>
