<template>
  <AppLayout>
    <div class="space-y-6">
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('admin.profitAnalysis.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.profitAnalysis.subtitle') }}</p>
        </div>
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadReport">
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
          <span>{{ t('admin.profitAnalysis.refresh') }}</span>
        </button>
      </div>

      <ProfitPageNav active="overview" />

      <section class="card space-y-4 p-4">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
          <div>
            <label class="input-label">{{ t('admin.profitAnalysis.timeRange') }}</label>
            <DateRangePicker v-model:start-date="startDate" v-model:end-date="endDate" @change="onDateRangeChange" />
          </div>

          <div class="relative" @focusout="closeAccountSearchOnBlur">
            <label class="input-label">{{ t('admin.profitAnalysis.account') }}</label>
            <input
              v-model="accountSearch"
              type="text"
              class="input"
              :placeholder="t('admin.profitAnalysis.searchAccount')"
              @focus="searchAccounts"
              @input="scheduleAccountSearch"
            />
            <div v-if="showAccountResults" class="absolute z-30 mt-1 max-h-56 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800">
              <button
                type="button"
                class="w-full px-3 py-2 text-left text-sm text-gray-600 hover:bg-gray-50 dark:text-gray-300 dark:hover:bg-dark-700"
                @click="selectAccount(null)"
              >{{ t('admin.profitAnalysis.allAccounts') }}</button>
              <button
                v-for="account in accountResults"
                :key="account.id"
                type="button"
                class="flex w-full items-center justify-between px-3 py-2 text-left text-sm hover:bg-gray-50 dark:hover:bg-dark-700"
                @click="selectAccount(account)"
              >
                <span class="truncate text-gray-800 dark:text-gray-100">{{ account.name }}</span>
                <span class="ml-2 text-xs text-gray-400">#{{ account.id }}</span>
              </button>
              <p v-if="accountSearch && accountResults.length === 0" class="px-3 py-2 text-sm text-gray-500">{{ t('common.noOptionsFound') }}</p>
            </div>
          </div>

          <div class="relative" @focusout="closeUserSearchOnBlur">
            <label class="input-label">{{ t('admin.profitAnalysis.customer') }}</label>
            <input
              v-model="userSearch"
              type="text"
              class="input"
              :placeholder="t('admin.profitAnalysis.searchCustomer')"
              @focus="searchUsers"
              @input="scheduleUserSearch"
            />
            <div v-if="showUserResults" class="absolute z-30 mt-1 max-h-56 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800">
              <button
                type="button"
                class="w-full px-3 py-2 text-left text-sm text-gray-600 hover:bg-gray-50 dark:text-gray-300 dark:hover:bg-dark-700"
                @click="selectUser(null)"
              >{{ t('admin.profitAnalysis.allCustomers') }}</button>
              <button
                v-for="user in userResults"
                :key="user.id"
                type="button"
                class="w-full truncate px-3 py-2 text-left text-sm text-gray-800 hover:bg-gray-50 dark:text-gray-100 dark:hover:bg-dark-700"
                @click="selectUser(user)"
              >{{ user.email }}</button>
              <p v-if="userSearch && userResults.length === 0" class="px-3 py-2 text-sm text-gray-500">{{ t('common.noOptionsFound') }}</p>
            </div>
          </div>

          <div>
            <label class="input-label">{{ t('admin.profitAnalysis.group') }}</label>
            <Select v-model="filters.group_id" :options="groupOptions" @change="loadReport" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.profitAnalysis.billingType') }}</label>
            <Select v-model="filters.billing_type" :options="billingTypeOptions" @change="loadReport" />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-4 border-t border-gray-100 pt-4 dark:border-dark-700 sm:grid-cols-[minmax(180px,1fr)_minmax(240px,2fr)_auto] sm:items-end">
          <div>
            <label class="input-label">{{ t('admin.profitAnalysis.model') }}</label>
            <input v-model="filters.model" type="text" class="input" :placeholder="t('admin.profitAnalysis.modelPlaceholder')" list="profit-analysis-models" @keyup.enter="loadReport" />
            <datalist id="profit-analysis-models">
              <option v-for="row in report?.models ?? []" :key="row.model" :value="row.model" />
            </datalist>
          </div>

          <div class="rounded-lg border border-amber-200 bg-amber-50/70 px-3 py-2.5 dark:border-amber-900/50 dark:bg-amber-900/10">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <label class="inline-flex items-center gap-2 text-sm font-medium text-gray-800 dark:text-gray-200">
                <input v-model="imageCostEnabled" type="checkbox" class="rounded border-gray-300 text-primary-600 focus:ring-primary-500" @change="loadReport" />
                {{ t('admin.profitAnalysis.applyImageCost') }}
              </label>
              <span class="inline-flex items-center rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-300">{{ t('admin.profitAnalysis.manualEstimate') }}</span>
            </div>
            <div class="mt-2 grid grid-cols-1 gap-3 sm:grid-cols-[minmax(180px,1fr)_140px]">
              <div>
                <label class="input-label">{{ t('admin.profitAnalysis.imageCostGroup') }}</label>
                <Select v-model="imageCostGroupId" :options="imageGroupOptions" :disabled="!imageCostEnabled" @change="loadReport" />
              </div>
              <div>
                <label class="input-label">{{ t('admin.profitAnalysis.imageUnitCost') }}</label>
                <div class="relative">
                  <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-sm text-gray-400">$</span>
                  <input v-model.number="imageCostPerImage" type="number" min="0.000001" step="0.01" class="input pl-7" :disabled="!imageCostEnabled" @change="loadReport" />
                </div>
              </div>
            </div>
            <p class="mt-2 text-xs text-gray-600 dark:text-gray-400">{{ t('admin.profitAnalysis.imageCostHint') }}</p>
          </div>

          <div class="flex gap-2 sm:justify-end">
            <button type="button" class="btn btn-secondary" @click="clearFilters">{{ t('admin.profitAnalysis.clearFilters') }}</button>
            <button type="button" class="btn btn-primary" :disabled="loading" @click="loadReport">
              <Icon name="search" size="sm" />
              {{ t('common.search') }}
            </button>
          </div>
        </div>
      </section>

      <details class="card space-y-4 p-4" data-test="profit-internal-adjustments">
        <summary id="profit-adjustment-title" class="cursor-pointer text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.profitAnalysis.manualAdjustment') }}</summary>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm tabular-nums text-gray-600 dark:text-gray-300" data-test="adjustment-total">{{ t('admin.profitAnalysis.adjustmentTotal') }} {{ formatAdjustmentAmount(report?.summary.manual_adjustment ?? 0) }}</span>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.profitAnalysis.adjustmentHint') }}</p>
        <form data-test="adjustment-form" novalidate @submit.prevent="saveAdjustment">
          <fieldset :disabled="savingAdjustment" class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-[160px_140px_180px_minmax(180px,1fr)_auto] xl:items-end">
            <div>
              <label for="profit-adjustment-date" class="input-label">{{ t('admin.profitAnalysis.adjustmentDate') }}</label>
              <input id="profit-adjustment-date" v-model="adjustmentForm.date" type="date" min="0001-01-01" max="9999-12-31" required class="input" />
            </div>
            <div>
              <label for="profit-adjustment-direction" class="input-label">{{ t('admin.profitAnalysis.adjustmentDirection') }}</label>
              <select id="profit-adjustment-direction" v-model="adjustmentForm.direction" class="input">
                <option value="increase">{{ t('admin.profitAnalysis.increaseProfit') }}</option>
                <option value="decrease">{{ t('admin.profitAnalysis.decreaseProfit') }}</option>
              </select>
            </div>
            <div>
              <label for="profit-adjustment-amount" class="input-label">{{ t('admin.profitAnalysis.adjustmentAmount') }}</label>
              <input id="profit-adjustment-amount" v-model="adjustmentForm.amount" type="number" min="0.000001" max="1000000000" step="0.000001" required class="input" />
            </div>
            <div>
              <label for="profit-adjustment-note" class="input-label">{{ t('admin.profitAnalysis.adjustmentNote') }}</label>
              <input id="profit-adjustment-note" v-model="adjustmentForm.note" type="text" maxlength="500" class="input" :placeholder="t('admin.profitAnalysis.adjustmentNotePlaceholder')" />
            </div>
            <button type="submit" class="btn btn-primary" :disabled="savingAdjustment" data-test="save-adjustment">{{ savingAdjustment ? t('admin.profitAnalysis.savingAdjustment') : t('admin.profitAnalysis.saveAdjustment') }}</button>
          </fieldset>
        </form>
        <p v-if="savedAdjustment" role="status" class="text-sm text-emerald-600 dark:text-emerald-400" data-test="adjustment-saved">{{ t('admin.profitAnalysis.adjustmentSaved') }} {{ savedAdjustment.date }} · {{ formatAdjustmentAmount(savedAdjustment.amount) }}</p>
        <p v-if="savedAdjustmentOutsideRange" class="text-xs text-amber-600 dark:text-amber-400" data-test="adjustment-outside-range">{{ t('admin.profitAnalysis.adjustmentOutsideRange') }}</p>
        <p v-if="hasEntityFilters" class="text-xs text-amber-600 dark:text-amber-400" data-test="adjustment-filtered">{{ t('admin.profitAnalysis.adjustmentFiltered') }}</p>
        <details v-if="report?.adjustments?.length" class="border-t border-gray-100 pt-3 dark:border-dark-700">
          <summary class="cursor-pointer text-sm font-medium text-gray-700 dark:text-gray-200">{{ t('admin.profitAnalysis.adjustmentHistory') }} ({{ report.adjustments.length }})</summary>
          <ul class="mt-2 max-h-56 space-y-2 overflow-y-auto" data-test="adjustment-history">
            <li v-for="adjustment in report.adjustments" :key="adjustment.id" class="flex flex-wrap gap-x-4 gap-y-1 rounded-lg bg-gray-50 px-3 py-2 text-sm dark:bg-dark-800">
              <span class="tabular-nums text-gray-600 dark:text-gray-300">{{ adjustment.date }}</span>
              <span class="tabular-nums font-medium" :class="adjustment.amount >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-red-600 dark:text-red-400'">{{ formatAdjustmentAmount(adjustment.amount) }}</span>
              <span class="min-w-0 break-all text-gray-500 dark:text-gray-400">{{ adjustment.note || '—' }}</span>
            </li>
          </ul>
        </details>
      </details>

      <div v-if="report?.summary.unpriced_image_requests" class="flex flex-col gap-1 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900 dark:border-amber-900/50 dark:bg-amber-900/10 dark:text-amber-200 sm:flex-row sm:items-center sm:justify-between">
        <span>{{ t('admin.profitAnalysis.costCoverageHint') }}</span>
        <span class="font-medium tabular-nums">
          {{ t('admin.profitAnalysis.unpricedImageRequests') }} {{ report.summary.unpriced_image_requests.toLocaleString() }}
          · {{ t('admin.profitAnalysis.unpricedImageRevenue') }} {{ formatMoney(report.summary.unpriced_image_revenue) }}
        </span>
      </div>

      <div v-if="loadError" role="alert" class="rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-700 dark:border-red-900/40 dark:bg-red-900/10 dark:text-red-300" data-test="profit-load-error">
        <p>{{ loadError }}</p>
        <p v-if="report" class="mt-1" data-test="profit-stale-notice">{{ t('admin.profitAnalysis.showingLastLoaded') }}</p>
        <button type="button" class="btn btn-secondary mt-3" :disabled="loading" data-test="retry-profit-report" @click="loadReport">{{ t('admin.profitAnalysis.retryLoad') }}</button>
      </div>

      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4" data-test="profit-metrics" :aria-busy="loading">
        <MetricCard :label="t('admin.profitAnalysis.customerAmount')" :value="report ? formatMoney(report.summary.revenue) : '—'" color="green" :caption="report ? t('admin.profitAnalysis.requests') + ' ' + report.summary.requests.toLocaleString() : t('admin.profitAnalysis.reportUnavailable')" />
        <MetricCard :label="t('admin.profitAnalysis.estimatedCost')" :value="report ? formatMoney(report.summary.estimated_cost) : '—'" color="amber" :caption="report ? coverageCaption : t('admin.profitAnalysis.reportUnavailable')" />
        <MetricCard :label="t('admin.profitAnalysis.grossProfit')" :value="report ? formatMoney(report.summary.profit) : '—'" :color="(report?.summary.profit ?? 0) >= 0 ? 'blue' : 'red'" :caption="t('admin.profitAnalysis.costCoverageHint')" />
        <MetricCard :label="t('admin.profitAnalysis.margin')" :value="report ? formatPercent(report.summary.margin) : '—'" :color="(report?.summary.profit ?? 0) >= 0 ? 'purple' : 'red'" :caption="!report ? t('admin.profitAnalysis.reportUnavailable') : report.summary.revenue ? t('admin.profitAnalysis.marginBasis') : t('admin.profitAnalysis.zeroRevenue')" />
      </div>

      <section class="card p-4">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.profitAnalysis.trend') }}</h2>
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ formatRange }}</span>
        </div>
        <div class="h-72">
          <div v-if="showReportLoading" class="flex h-full items-center justify-center"><LoadingSpinner /></div>
          <Line v-else-if="chartData" :data="chartData" :options="chartOptions" />
          <div v-else class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-gray-400">{{ t(report ? 'admin.profitAnalysis.noData' : 'admin.profitAnalysis.reportUnavailable') }}</div>
        </div>
      </section>

      <section class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-200 px-4 dark:border-dark-700">
          <h2 class="py-4 text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.profitAnalysis.rankings') }}</h2>
          <div class="flex max-w-full overflow-x-auto">
            <button
              v-for="tab in rankingTabs"
              :key="tab.key"
              type="button"
              class="-mb-px border-b-2 px-3 py-3 text-sm font-medium transition-colors"
              :class="activeTab === tab.key ? 'border-primary-500 text-primary-600 dark:text-primary-400' : 'border-transparent text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
              @click="activeTab = tab.key"
            >{{ tab.label }}</button>
          </div>
        </div>
        <div class="overflow-x-auto">
          <table class="min-w-full divide-y divide-gray-200 dark:divide-dark-700">
            <thead class="bg-gray-50 dark:bg-dark-800/60">
              <tr>
                <th class="table-head">{{ t('admin.profitAnalysis.name') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.requests') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.imageCount') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.customerAmount') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.estimatedCost') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.grossProfit') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.margin') }}</th>
                <th class="table-head text-right">{{ t('admin.profitAnalysis.costCoverage') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
              <tr v-for="(row, index) in activeRows" :key="rowKey(row)" class="hover:bg-gray-50 dark:hover:bg-dark-800/50" :class="isDrilldownRow(row) ? 'cursor-pointer' : ''" @click="drillDown(row)">
                <td class="table-cell">
                  <span class="mr-2 inline-flex h-6 w-6 items-center justify-center rounded-full bg-gray-100 text-xs font-semibold text-gray-500 dark:bg-dark-700 dark:text-gray-300">{{ index + 1 }}</span>
                  <span class="font-medium text-gray-800 dark:text-gray-100">{{ rowLabel(row) }}</span>
                </td>
                <td class="table-cell text-right tabular-nums">{{ row.requests.toLocaleString() }}</td>
                <td class="table-cell text-right tabular-nums">{{ row.image_count.toLocaleString() }}</td>
                <td class="table-cell text-right tabular-nums">{{ formatMoney(row.revenue) }}</td>
                <td class="table-cell text-right tabular-nums">{{ formatMoney(row.estimated_cost) }}</td>
                <td class="table-cell text-right tabular-nums" :class="row.profit >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-red-600 dark:text-red-400'">{{ formatMoney(row.profit) }}</td>
                <td class="table-cell text-right tabular-nums">{{ formatPercent(row.margin) }}</td>
                <td class="table-cell text-right tabular-nums">{{ formatPercent(row.cost_coverage) }}</td>
              </tr>
              <tr v-if="!loading && activeRows.length === 0">
                <td colspan="8" class="px-4 py-12 text-center text-sm text-gray-500 dark:text-gray-400">{{ t(report ? 'admin.profitAnalysis.noData' : 'admin.profitAnalysis.reportUnavailable') }}</td>
              </tr>
              <tr v-if="loading">
                <td colspan="8" class="px-4 py-12 text-center"><LoadingSpinner /></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineComponent, h, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { inject } from 'vue'
import { routeLocationKey } from 'vue-router'
import { Line } from 'vue-chartjs'
import {
  Chart as ChartJS,
  CategoryScale,
  Filler,
  Legend,
  LinearScale,
  LineElement,
  PointElement,
  Tooltip
} from 'chart.js'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { adminProfitAPI } from '@/api/admin/profit'
import type {
  ProfitAnalysisAccountRow,
  ProfitAnalysisFilters,
  ProfitAnalysisGroupRow,
  ProfitAnalysisModelRow,
  ProfitAnalysisReport,
  ProfitAnalysisUserRow,
  ProfitAdjustment
} from '@/api/admin/profit'
import AppLayout from '@/components/layout/AppLayout.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Select from '@/components/common/Select.vue'
import ProfitPageNav from '@/components/profit/ProfitPageNav.vue'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

ChartJS.register(CategoryScale, Filler, Legend, LinearScale, LineElement, PointElement, Tooltip)

const { t, locale } = useI18n()
const appStore = useAppStore()
const currentRoute = inject(routeLocationKey, null)

type RankingTab = 'accounts' | 'users' | 'groups' | 'models'
type RankingRow = ProfitAnalysisAccountRow | ProfitAnalysisUserRow | ProfitAnalysisGroupRow | ProfitAnalysisModelRow
type SimpleAccount = { id: number; name: string }
type SimpleUser = { id: number; email: string; deleted: boolean }

const today = new Date()
const start = new Date(today)
start.setDate(start.getDate() - 29)
const toDateString = (date: Date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`

const startDate = ref(toDateString(start))
const endDate = ref(toDateString(today))
const filters = reactive<{
  account_id?: number
  user_id?: number
  group_id: number | null
  model: string
  billing_type: number | null
}>({ group_id: null, model: '', billing_type: null })
const loading = ref(false)
const report = ref<ProfitAnalysisReport | null>(null)
const loadError = ref('')
const groups = ref<Array<{ id: number; name: string }>>([])
const activeTab = ref<RankingTab>('accounts')
const imageCostEnabled = ref(false)
const imageCostGroupId = ref<number | null>(null)
const imageCostPerImage = ref(0.06)
const adjustmentForm = reactive({ date: toDateString(today), direction: 'increase', amount: '', note: '' })
const savingAdjustment = ref(false)
const savedAdjustment = ref<ProfitAdjustment | null>(null)
// Retain confirmed writes until leaving the page, even if a read returns an older snapshot.
const confirmedAdjustments: ProfitAdjustment[] = []
let reportFilters: ProfitAnalysisFilters | null = null
const showReportLoading = computed(() => loading.value && (!report.value || JSON.stringify(reportFilters) !== JSON.stringify(buildFilters())))
const hasEntityFilters = computed(() => Boolean(filters.account_id || filters.user_id || filters.group_id || filters.model.trim() || filters.billing_type !== null))
const savedAdjustmentOutsideRange = computed(() => Boolean(savedAdjustment.value && (savedAdjustment.value.date < startDate.value || savedAdjustment.value.date > endDate.value)))

const accountSearch = ref('')
const accountResults = ref<SimpleAccount[]>([])
const showAccountResults = ref(false)
let accountSearchTimer: ReturnType<typeof setTimeout> | null = null
const userSearch = ref('')
const userResults = ref<SimpleUser[]>([])
const showUserResults = ref(false)
let userSearchTimer: ReturnType<typeof setTimeout> | null = null
let requestSequence = 0
let activeController: AbortController | null = null
let disposed = false

const groupOptions = computed(() => [
  { value: null, label: t('admin.profitAnalysis.allGroups') },
  ...groups.value.map((group) => ({ value: group.id, label: group.name }))
])
const imageGroupOptions = computed(() => [
  { value: null, label: t('admin.profitAnalysis.selectImageGroup') },
  ...groups.value.map((group) => ({ value: group.id, label: group.name }))
])
const billingTypeOptions = computed(() => [
  { value: null, label: t('admin.profitAnalysis.allBillingTypes') },
  { value: 0, label: t('admin.profitAnalysis.balance') },
  { value: 1, label: t('admin.profitAnalysis.subscription') }
])

const rankingTabs = computed(() => [
  { key: 'accounts' as const, label: t('admin.profitAnalysis.accountTab') },
  { key: 'users' as const, label: t('admin.profitAnalysis.customerTab') },
  { key: 'groups' as const, label: t('admin.profitAnalysis.groupTab') },
  { key: 'models' as const, label: t('admin.profitAnalysis.modelTab') }
])

const activeRows = computed<RankingRow[]>(() => report.value?.[activeTab.value] ?? [])
const coverageCaption = computed(() => {
  const coverage = report.value?.summary.cost_coverage ?? 0
  return `${t('admin.profitAnalysis.costCoverage')} ${formatPercent(coverage)}`
})
const formatRange = computed(() => `${startDate.value} — ${endDate.value}`)

const chartData = computed(() => {
  const daily = report.value?.daily ?? []
  if (!daily.length) return null
  return {
    labels: daily.map((point) => point.date),
    datasets: [
      {
        label: t('admin.profitAnalysis.revenue'),
        data: daily.map((point) => point.revenue),
        borderColor: '#10b981',
        backgroundColor: 'rgba(16, 185, 129, 0.1)',
        fill: true,
        tension: 0.3,
        pointRadius: 2
      },
      {
        label: t('admin.profitAnalysis.estimatedCost'),
        data: daily.map((point) => point.estimated_cost),
        borderColor: '#f59e0b',
        backgroundColor: 'rgba(245, 158, 11, 0.08)',
        fill: true,
        tension: 0.3,
        pointRadius: 2
      },
      {
        label: t('admin.profitAnalysis.profit'),
        data: daily.map((point) => point.profit),
        borderColor: '#6366f1',
        backgroundColor: 'rgba(99, 102, 241, 0.08)',
        fill: false,
        tension: 0.3,
        pointRadius: 2
      }
    ]
  }
})

const chartOptions = computed(() => {
  const dark = document.documentElement.classList.contains('dark')
  const grid = dark ? '#374151' : '#e5e7eb'
  const text = dark ? '#d1d5db' : '#4b5563'
  return {
    responsive: true,
    maintainAspectRatio: false,
    interaction: { intersect: false, mode: 'index' as const },
    plugins: {
      legend: { position: 'top' as const, labels: { color: text, usePointStyle: true, padding: 16 } },
      tooltip: {
        callbacks: {
          label: (context: { dataset: { label?: string }; parsed: { y: number | null } }) => `${context.dataset.label}: ${formatMoney(context.parsed.y ?? 0)}`
        }
      }
    },
    scales: {
      x: { grid: { color: grid }, ticks: { color: text, maxRotation: 0, autoSkip: true } },
      y: { grid: { color: grid }, ticks: { color: text, callback: (value: string | number) => `$${Number(value).toFixed(2)}` } }
    }
  }
})

const MetricCard = defineComponent({
  props: {
    label: { type: String, required: true },
    value: { type: String, required: true },
    caption: { type: String, required: true },
    color: { type: String, required: true }
  },
  setup(props) {
    const colors: Record<string, string> = {
      green: 'bg-emerald-100 text-emerald-600 dark:bg-emerald-900/30 dark:text-emerald-400',
      amber: 'bg-amber-100 text-amber-600 dark:bg-amber-900/30 dark:text-amber-400',
      blue: 'bg-blue-100 text-blue-600 dark:bg-blue-900/30 dark:text-blue-400',
      purple: 'bg-violet-100 text-violet-600 dark:bg-violet-900/30 dark:text-violet-400',
      red: 'bg-red-100 text-red-600 dark:bg-red-900/30 dark:text-red-400'
    }
    return () => h('div', { class: 'card flex min-w-0 items-center gap-3 p-4' }, [
      h('div', { class: ['rounded-lg p-2', colors[props.color] ?? colors.blue] }, [h(Icon, { name: 'chart', size: 'md' })]),
      h('div', { class: 'min-w-0' }, [
        h('p', { class: 'text-xs font-medium text-gray-500 dark:text-gray-400' }, props.label),
        h('p', { class: 'mt-1 truncate text-xl font-semibold tabular-nums text-gray-900 dark:text-white' }, props.value),
        h('p', { class: 'mt-1 truncate text-xs text-gray-500 dark:text-gray-400' }, props.caption)
      ])
    ])
  }
})

function formatMoney(value: number): string {
  return new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', minimumFractionDigits: 4, maximumFractionDigits: 4 }).format(value)
}

function formatPercent(value: number): string {
  return `${(value * 100).toFixed(2)}%`
}

function formatAdjustmentAmount(value: number): string {
  return new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', minimumFractionDigits: 4, maximumFractionDigits: 6, signDisplay: 'exceptZero' }).format(value)
}

async function saveAdjustment() {
  if (savingAdjustment.value || disposed) return
  const date = adjustmentForm.date
  const parsedDate = new Date(`${date}T00:00:00Z`)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || date < '0001-01-01' || !Number.isFinite(parsedDate.getTime()) || parsedDate.toISOString().slice(0, 10) !== date) {
    appStore.showError(t('admin.profitAnalysis.invalidAdjustmentDate'))
    return
  }
  const rawAmount = String(adjustmentForm.amount).trim()
  const amount = Number(rawAmount)
  if (!/^\d+(?:\.\d{1,6})?$/.test(rawAmount) || !Number.isFinite(amount) || amount <= 0 || amount > 1_000_000_000) {
    appStore.showError(t('admin.profitAnalysis.invalidAdjustmentAmount'))
    return
  }
  const note = adjustmentForm.note.trim()
  if ([...note].length > 500) {
    appStore.showError(t('admin.profitAnalysis.invalidAdjustmentNote'))
    return
  }
  savingAdjustment.value = true
  try {
    const adjustment = await adminProfitAPI.createProfitAdjustment({ date, amount: adjustmentForm.direction === 'decrease' ? -amount : amount, note })
    if (disposed) return
    savedAdjustment.value = adjustment
    confirmedAdjustments.push(adjustment)
    if (report.value && reportFilters) {
      report.value = applyConfirmedAdjustments(report.value, reportFilters)
    }
    adjustmentForm.amount = ''
    adjustmentForm.note = ''
    // Keep the saved confirmation even if reloading the report fails, so a retry
    // of the read cannot be mistaken for a failed write and duplicate the entry.
    await loadReport()
  } catch (error: unknown) {
    if (!disposed) appStore.showError(extractI18nErrorMessage(error, t, 'admin.profitAnalysis', t('admin.profitAnalysis.failedToSaveAdjustment')))
  } finally {
    savingAdjustment.value = false
  }
}

function buildFilters() {
  return {
    start_date: startDate.value,
    end_date: endDate.value,
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    account_id: filters.account_id,
    user_id: filters.user_id,
    group_id: filters.group_id ?? undefined,
    model: filters.model.trim() || undefined,
    billing_type: filters.billing_type ?? undefined,
    ...(imageCostEnabled.value && imageCostGroupId.value !== null && imageCostPerImage.value > 0
      ? { image_group_id: imageCostGroupId.value, image_cost_per_image: imageCostPerImage.value }
      : {})
  }
}

// Add decimal money values without accumulating binary floating-point residues.
function addProfitAmounts(left: number, right: number): number {
  const decimal = (value: number) => {
    const [coefficient, exponent = '0'] = String(value).split('e')
    const [whole, fraction = ''] = coefficient!.split('.')
    return { units: BigInt(whole! + fraction), scale: fraction.length - Number(exponent) }
  }
  const a = decimal(left)
  const b = decimal(right)
  const scale = Math.max(a.scale, b.scale, 0)
  const units = a.units * 10n ** BigInt(scale - a.scale) + b.units * 10n ** BigInt(scale - b.scale)
  return Number(`${units}e-${scale}`)
}

function adjustmentsForScope(scope: ProfitAnalysisFilters): ProfitAdjustment[] {
  if (scope.account_id || scope.user_id || scope.group_id || scope.model || scope.billing_type !== undefined) return []
  return confirmedAdjustments.filter((adjustment) => adjustment.date >= scope.start_date && adjustment.date <= scope.end_date)
}

function applyConfirmedAdjustments(response: ProfitAnalysisReport, scope: ProfitAnalysisFilters): ProfitAnalysisReport {
  const missing = adjustmentsForScope(scope).filter((adjustment) => !response.adjustments?.some((entry) => entry.id === adjustment.id))
  if (missing.length === 0) return response

  const summary = { ...response.summary }
  const daily = response.daily.map((day) => ({ ...day }))
  // Unpriced revenue is excluded from the margin denominator, just as on the server.
  const coveredRevenue = addProfitAmounts(summary.revenue, -summary.unpriced_image_revenue)
  for (const adjustment of missing) {
    summary.manual_adjustment = addProfitAmounts(summary.manual_adjustment ?? 0, adjustment.amount)
    summary.profit = addProfitAmounts(summary.profit, adjustment.amount)
    let day = daily.find((entry) => entry.date === adjustment.date)
    if (!day) {
      day = { date: adjustment.date, revenue: 0, estimated_cost: 0, profit: 0, manual_adjustment: 0 }
      daily.push(day)
    }
    day.manual_adjustment = addProfitAmounts(day.manual_adjustment ?? 0, adjustment.amount)
    day.profit = addProfitAmounts(day.profit, adjustment.amount)
  }
  summary.margin = coveredRevenue > 0 ? summary.profit / coveredRevenue : 0
  return {
    ...response,
    summary,
    daily: daily.sort((a, b) => a.date.localeCompare(b.date)),
    adjustments: [...(response.adjustments ?? []), ...missing].sort((a, b) => b.date.localeCompare(a.date) || b.id - a.id)
  }
}

async function loadReport() {
  if (disposed) return
  activeController?.abort()
  const controller = new AbortController()
  activeController = controller
  const sequence = ++requestSequence
  loading.value = true
  const scope = buildFilters()
  loadError.value = ''
  // Never show numbers belonging to another filter while a new request runs.
  if (JSON.stringify(reportFilters) !== JSON.stringify(scope)) {
    report.value = null
    reportFilters = null
  }
  try {
    const response = await adminProfitAPI.getProfitAnalysis(scope, { signal: controller.signal })
    if (sequence === requestSequence) {
      report.value = applyConfirmedAdjustments(response, scope)
      reportFilters = scope
    }
  } catch (error: unknown) {
    if (controller.signal.aborted || sequence !== requestSequence || disposed) return
    // A failed read is not a zero-profit report and does not erase the last
    // successful result for this exact scope (or a confirmed local adjustment).
    const failure = error && typeof error === 'object' ? error as { code?: string; status?: number } : null
    loadError.value = failure?.code === 'ECONNABORTED' || failure?.code === 'ETIMEDOUT'
      ? t('admin.profitAnalysis.loadTimedOut')
      : failure?.status === 0 || failure?.code === 'ERR_NETWORK'
        ? t('admin.profitAnalysis.loadNetworkFailed')
        : extractI18nErrorMessage(error, t, 'admin.profitAnalysis', t('admin.profitAnalysis.failedToLoad'))
    appStore.showError(loadError.value)
  } finally {
    if (sequence === requestSequence) loading.value = false
  }
}

async function loadGroups() {
  try {
    groups.value = await adminAPI.groups.getAllIncludingInactive()
    const bananaGroup = groups.value.find((group) => /banana|香蕉/i.test(group.name))
    if (bananaGroup) {
      imageCostGroupId.value = bananaGroup.id
      imageCostEnabled.value = true
    }
  } catch {
    groups.value = []
  }
}

function scheduleAccountSearch() {
  if (accountSearchTimer) clearTimeout(accountSearchTimer)
  accountSearchTimer = setTimeout(searchAccounts, 250)
}

async function searchAccounts() {
  showAccountResults.value = true
  try {
    const result = await adminAPI.accounts.list(1, 30, { search: accountSearch.value || undefined, lite: 'true' })
    accountResults.value = result.items.map((account) => ({ id: account.id, name: account.name || `#${account.id}` }))
  } catch {
    accountResults.value = []
  }
}

function selectAccount(account: SimpleAccount | null) {
  filters.account_id = account?.id
  accountSearch.value = account?.name ?? ''
  showAccountResults.value = false
  loadReport()
}

function closeAccountSearchOnBlur(event: FocusEvent) {
  const container = event.currentTarget as HTMLElement
  if (!container.contains(event.relatedTarget as Node | null)) showAccountResults.value = false
}

function scheduleUserSearch() {
  if (userSearchTimer) clearTimeout(userSearchTimer)
  userSearchTimer = setTimeout(searchUsers, 250)
}

async function searchUsers() {
  showUserResults.value = true
  try {
    userResults.value = await adminAPI.usage.searchUsers(userSearch.value)
  } catch {
    userResults.value = []
  }
}

function selectUser(user: SimpleUser | null) {
  filters.user_id = user?.id
  userSearch.value = user?.email ?? ''
  showUserResults.value = false
  loadReport()
}

function closeUserSearchOnBlur(event: FocusEvent) {
  const container = event.currentTarget as HTMLElement
  if (!container.contains(event.relatedTarget as Node | null)) showUserResults.value = false
}

function clearFilters() {
  filters.account_id = undefined
  filters.user_id = undefined
  filters.group_id = null
  filters.model = ''
  filters.billing_type = null
  accountSearch.value = ''
  userSearch.value = ''
  loadReport()
}

function onDateRangeChange(range: { startDate: string; endDate: string }) {
  startDate.value = range.startDate
  endDate.value = range.endDate
  loadReport()
}

function rowLabel(row: RankingRow): string {
  if ('account_name' in row) return row.account_name || `#${row.account_id}`
  if ('email' in row) return row.email || `#${row.user_id}`
  if ('group_name' in row) return row.group_name || `#${row.group_id}`
  return row.model
}

function rowKey(row: RankingRow): number | string {
  if ('account_id' in row) return `account-${row.account_id}`
  if ('user_id' in row) return `user-${row.user_id}`
  if ('group_id' in row) return `group-${row.group_id}`
  return `model-${row.model}`
}

function isDrilldownRow(row: RankingRow): boolean {
  if ('group_id' in row) return row.group_id > 0
  return 'account_id' in row || 'user_id' in row || 'model' in row
}

function drillDown(row: RankingRow) {
  if (!isDrilldownRow(row)) return
  if ('account_id' in row) {
    filters.account_id = row.account_id
    accountSearch.value = row.account_name
  } else if ('user_id' in row) {
    filters.user_id = row.user_id
    userSearch.value = row.email
  } else if ('group_id' in row) {
    filters.group_id = row.group_id
  } else {
    filters.model = row.model
  }
  loadReport()
}

onMounted(async () => {
  // Links from a confirmed scoped recalculation reopen the same report scope.
  const query = currentRoute?.query ?? Object.fromEntries(new URLSearchParams(window.location.search))
  const queryValue = (key: string) => typeof query[key] === 'string' ? query[key] as string : ''
  const isDate = (value: string) => {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value < '0001-01-01') return false
    const parsed = new Date(`${value}T00:00:00Z`)
    return Number.isFinite(parsed.getTime()) && parsed.toISOString().slice(0, 10) === value
  }
  if (isDate(queryValue('start_date')) && isDate(queryValue('end_date')) && queryValue('start_date') <= queryValue('end_date')) {
    startDate.value = queryValue('start_date')
    endDate.value = queryValue('end_date')
  }
  const entityID = (key: string) => /^\d+$/.test(queryValue(key)) && Number.isSafeInteger(Number(queryValue(key))) && Number(queryValue(key)) > 0 ? Number(queryValue(key)) : undefined
  filters.user_id = entityID('user_id')
  filters.group_id = entityID('group_id') ?? null
  if (filters.user_id) userSearch.value = `#${filters.user_id}`
  await loadGroups()
  if (disposed) return
  await loadReport()
})

onBeforeUnmount(() => {
  disposed = true
  requestSequence += 1
  activeController?.abort()
  if (accountSearchTimer) clearTimeout(accountSearchTimer)
  if (userSearchTimer) clearTimeout(userSearchTimer)
})
</script>

<style scoped>
.table-head {
  @apply px-4 py-3 text-left text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400;
}

.table-cell {
  @apply whitespace-nowrap px-4 py-3 text-sm text-gray-700 dark:text-gray-300;
}
</style>
