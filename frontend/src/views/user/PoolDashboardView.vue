<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6 lg:px-8">
      <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p class="text-sm font-medium text-primary-600 dark:text-primary-400">{{ activeGroup?.group_name || 'CCMAX' }}</p>
          <h1 class="mt-1 text-2xl font-bold tracking-tight text-gray-900 dark:text-white">{{ t('poolDashboard.title') }}</h1>
          <p class="mt-2 max-w-3xl text-sm text-gray-500 dark:text-gray-400">{{ t('poolDashboard.descriptor') }}</p>
          <p v-if="poolInfo" class="mt-2 text-xs text-gray-500 dark:text-gray-400">
            {{ poolInfo.name || activeGroup?.group_name }} · {{ agentInfo.displayName || agentInfo.username || '—' }} · {{ poolInfo.product || '—' }} · {{ t('poolDashboard.poolMembers', { count: poolInfo.memberCount ?? accounts.length }) }}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <span v-if="updatedAt" class="hidden text-xs text-gray-400 sm:inline">{{ t('poolDashboard.updatedAt') }} · {{ updatedAt }}</span>
          <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadUsage(true)">
            <Icon name="refresh" size="sm" class="mr-2" :class="loading && 'animate-spin'" />{{ t('poolDashboard.refresh') }}
          </button>
        </div>
      </header>

      <div v-if="accessLoading" class="card p-8 text-center text-sm text-gray-500">{{ t('poolDashboard.loadingAccess') }}</div>
      <div v-else-if="!activeGroup" class="rounded-xl border border-amber-200 bg-amber-50 p-5 text-sm text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-200">
        {{ t('poolDashboard.noAccess') }} {{ t('poolDashboard.contactAdmin') }}
      </div>
      <template v-else>
        <div v-if="error" class="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-300">{{ error }}</div>
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <div class="card p-5">
            <p class="text-sm text-gray-500">{{ t('poolDashboard.poolAccounts') }}</p>
            <p class="mt-2 text-3xl font-semibold text-gray-900 dark:text-white">{{ accountCount }}</p>
            <p class="mt-1 text-xs text-gray-400">{{ t('poolDashboard.boundByKey') }}</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500">{{ t('poolDashboard.schedulableAccounts') }}</p>
            <p class="mt-2 text-3xl font-semibold text-emerald-600">{{ schedulableCount }}</p>
            <p class="mt-1 text-xs text-gray-400">{{ t('poolDashboard.upstreamSchedulable') }}</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500">{{ t('poolDashboard.nearLimitAccounts') }}</p>
            <p class="mt-2 text-3xl font-semibold text-amber-600">{{ nearLimitCount }}</p>
            <p class="mt-1 text-xs text-gray-400">{{ t('poolDashboard.nearLimit') }}</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500">{{ t('poolDashboard.todayCost') }}</p>
            <p class="mt-2 text-3xl font-semibold text-gray-900 dark:text-white">{{ formatMoney(todayCost) }}</p>
            <p class="mt-1 text-xs text-gray-400">{{ t('poolDashboard.today') }}</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500">{{ t('poolDashboard.todayRequests') }}</p>
            <p class="mt-2 text-3xl font-semibold text-gray-900 dark:text-white">{{ todayRequests.toLocaleString() }}</p>
            <p class="mt-1 text-xs text-gray-400">{{ t('poolDashboard.today') }}</p>
          </div>
          <div class="card p-5">
            <p class="text-sm text-gray-500">{{ t('poolDashboard.todayTokens') }}</p>
            <p class="mt-2 text-3xl font-semibold text-gray-900 dark:text-white">{{ todayTokens.toLocaleString() }}</p>
            <p class="mt-1 text-xs text-gray-400">{{ t('poolDashboard.today') }}</p>
          </div>
        </div>

        <section class="card overflow-hidden">
          <div class="border-b border-gray-100 px-5 py-4 dark:border-dark-700">
            <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('poolDashboard.quotaTitle') }}</h2>
            <p class="mt-1 text-xs text-gray-500">{{ t('poolDashboard.quotaHint') }}</p>
          </div>
          <div v-if="loading && !usageData" class="p-10 text-center text-sm text-gray-500">{{ t('poolDashboard.loadingUsage') }}</div>
          <div v-else-if="accounts.length" class="divide-y divide-gray-100 dark:divide-dark-700">
            <article v-for="(account, index) in accounts" :key="String(account.vmId ?? account.id ?? index)" class="p-5">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="min-w-0">
                  <h3 class="truncate font-semibold text-gray-900 dark:text-white">{{ maskedAccountName(account) }}</h3>
                  <p class="mt-1 text-xs text-gray-500">{{ account.plan || account.tier || account.vmId || t('poolDashboard.upstreamAccount') }}</p>
                </div>
                <div class="flex flex-wrap gap-2">
                  <span class="rounded-full px-2.5 py-1 text-xs font-medium" :class="isSchedulable(account) ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'">{{ isSchedulable(account) ? t('poolDashboard.schedulable') : t('poolDashboard.unschedulable') }}</span>
                  <span class="rounded-full bg-blue-50 px-2.5 py-1 text-xs font-medium text-blue-700 dark:bg-blue-900/30 dark:text-blue-300">{{ account.status || t('poolDashboard.unknownStatus') }}</span>
                  <span v-if="account.nearLimit" class="rounded-full bg-amber-100 px-2.5 py-1 text-xs font-medium text-amber-800 dark:bg-amber-900/30 dark:text-amber-300">{{ t('poolDashboard.nearLimit') }}</span>
                  <span v-if="(account.maxConcurrency ?? account.concurrency) != null" class="rounded-full bg-gray-100 px-2.5 py-1 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">{{ t('poolDashboard.concurrency', { count: account.maxConcurrency ?? account.concurrency }) }}</span>
                  <span class="rounded-full px-2.5 py-1 text-xs" :class="account.hasCredential ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300' : 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'">{{ account.hasCredential ? t('poolDashboard.credentialReady') : t('poolDashboard.credentialMissing') }}</span>
                </div>
              </div>
              <div v-if="quotaMeters(account).length" class="mt-4 grid gap-4 sm:grid-cols-2">
                <div v-for="meter in quotaMeters(account)" :key="meter.key">
                  <div class="mb-1.5 flex items-center justify-between text-xs">
                    <span class="text-gray-500">{{ t(meter.label) }}</span>
                    <span class="font-medium text-gray-700 dark:text-gray-200">{{ meter.value }}% <span v-if="account[meter.resetKey]" class="font-normal text-gray-400">{{ t('poolDashboard.resetAt', { time: formatDate(account[meter.resetKey]) }) }}</span></span>
                  </div>
                  <div class="h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                    <div class="h-full rounded-full transition-all" :class="meter.value >= 90 ? 'bg-amber-500' : 'bg-primary-500'" :style="{ width: `${meter.value}%` }"></div>
                  </div>
                </div>
              </div>
              <div class="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <div v-for="field in accountMetrics(account)" :key="field.key" class="rounded-lg bg-gray-50 px-3 py-2 dark:bg-dark-800">
                  <p class="text-xs text-gray-500">{{ humanize(field.key) }}</p>
                  <p class="mt-1 break-all text-sm font-medium text-gray-800 dark:text-gray-200">{{ displayValue(field.value, field.key) }}</p>
                </div>
              </div>
              <details class="mt-3">
                <summary class="cursor-pointer text-xs text-gray-500">{{ t('poolDashboard.rawFields') }}</summary>
                <pre class="mt-2 max-h-72 overflow-auto rounded-lg bg-gray-950 p-3 text-xs leading-5 text-gray-100">{{ pretty(account) }}</pre>
              </details>
            </article>
          </div>
          <div v-else class="p-10 text-center text-sm text-gray-500">{{ t('poolDashboard.emptyAccounts') }}</div>
        </section>

        <section class="card p-5">
          <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
            <div>
              <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('poolDashboard.traceTitle') }}</h2>
              <p class="mt-1 max-w-3xl text-xs leading-5 text-gray-500">{{ t('poolDashboard.traceHelp') }}</p>
            </div>
          </div>
          <form class="mt-4 flex flex-col gap-3 sm:flex-row" @submit.prevent="traceRequest">
            <input v-model.trim="requestId" class="input min-w-0 flex-1 font-mono" type="text" autocomplete="off" :placeholder="t('poolDashboard.requestIdPlaceholder')" required />
            <label v-if="activeGroup.allow_body" class="flex shrink-0 items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
              <input v-model="includeBody" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />{{ t('poolDashboard.includeBody') }}
            </label>
            <button type="submit" class="btn btn-primary shrink-0" :disabled="traceLoading || !requestId">{{ traceLoading ? t('poolDashboard.querying') : t('poolDashboard.query') }}</button>
          </form>
          <div v-if="traceError" class="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ traceError }}</div>
          <div v-if="traceResult" class="mt-4">
            <div class="mb-2 flex flex-wrap items-center gap-2 text-xs text-gray-500">
              <span v-if="traceResolvedId" class="rounded bg-primary-50 px-2 py-1 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300">{{ t('poolDashboard.upstreamId', { id: traceResolvedId }) }}</span>
              <span v-if="traceWasMapped" class="rounded bg-emerald-50 px-2 py-1 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300">{{ t('poolDashboard.mapped') }}</span>
            </div>
            <pre class="max-h-[34rem] overflow-auto rounded-xl bg-gray-950 p-4 text-xs leading-5 text-gray-100">{{ pretty(traceResult) }}</pre>
          </div>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { poolDashboardAPI, type PoolDashboardAccess } from '@/api/poolDashboard'
import { extractApiErrorMessage } from '@/utils/apiError'

type Account = Record<string, any>
const route = useRoute()
const { t } = useI18n()
const accessList = ref<PoolDashboardAccess[]>([])
const accessLoading = ref(true)
const loading = ref(false)
const error = ref('')
const usageData = ref<Record<string, any> | null>(null)
const requestId = ref('')
const includeBody = ref(false)
const traceLoading = ref(false)
const traceError = ref('')
const traceResult = ref<Record<string, unknown> | null>(null)
const traceResolvedId = ref('')
const traceWasMapped = ref(false)

const groupId = computed(() => Number(route.params.groupId))
const activeGroup = computed(() => accessList.value.find(item => item.group_id === groupId.value))
const data = computed(() => (usageData.value?.data as Record<string, any> | undefined) ?? usageData.value ?? {})
const accounts = computed<Account[]>(() => Array.isArray(data.value.accounts) ? data.value.accounts : [])
const poolInfo = computed<Record<string, any>>(() => data.value.pool ?? {})
const agentInfo = computed<Record<string, any>>(() => data.value.agent ?? {})
const accountCount = computed(() => Number(data.value.count ?? accounts.value.length))
const schedulableCount = computed(() => accounts.value.filter(isSchedulable).length)
const nearLimitCount = computed(() => accounts.value.filter(account => account.nearLimit === true).length)
function sumAccountMetric(key: string): number {
  return accounts.value.reduce((total, account) => {
    const value = Number(account[key])
    return Number.isFinite(value) ? total + value : total
  }, 0)
}
const todayCost = computed(() => sumAccountMetric('todayCost'))
const todayRequests = computed(() => sumAccountMetric('todayRequests'))
const todayTokens = computed(() => sumAccountMetric('todayTokens'))
const updatedAt = computed(() => data.value.generatedAt ? new Date(data.value.generatedAt).toLocaleString() : '')
function formatMoney(value: number) { return `$${value.toFixed(2)}` }
function isSchedulable(account: Account): boolean {
  return account.schedulable === true || account.schedulable === 1 || account.schedulable === 'true'
}

function accountMetrics(account: Account) {
  const preferred = /usage|quota|limit|reset|concurr|today|5h|7d|month|week|day|balance|credit|credential|lifetime|total/i
  return Object.entries(account).filter(([key, value]) => preferred.test(key) && value != null && typeof value !== 'object').map(([key, value]) => ({ key, value }))
}

function maskedAccountName(account: Account): string {
  const identity = account.email || account.name || account.username || account.accountName || account.vmId || account.vm_id
  return identity ? maskAccountIdentifier(identity) : t('poolDashboard.accountLabel', { index: accounts.value.indexOf(account) + 1 })
}

function maskAccountIdentifier(value: unknown): string {
  const source = String(value ?? '').trim()
  if (!source) return '—'

  const atIndex = source.indexOf('@')
  if (atIndex > 0) {
    const local = source.slice(0, atIndex)
    const domain = source.slice(atIndex + 1)
    const visible = local.slice(0, Math.min(2, local.length))
    return `${visible}${'*'.repeat(Math.max(3, local.length - visible.length))}@${domain}`
  }

  if (source.length <= 2) return `${source.slice(0, 1)}*`
  return `${source.slice(0, 1)}${'*'.repeat(Math.max(3, source.length - 2))}${source.slice(-1)}`
}

function isIdentityField(key: string): boolean {
  return /^(?:email|name|username|account(?:Name|_name|Id|_id)?|vmId|vm_id|login|loginEmail|userEmail)$/i.test(key)
}

function sanitizeForDisplay(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(item => sanitizeForDisplay(item))
  if (!value || typeof value !== 'object') return value

  return Object.fromEntries(Object.entries(value as Record<string, unknown>).map(([key, item]) => [
    key,
    isIdentityField(key) && typeof item !== 'object' ? maskAccountIdentifier(item) : sanitizeForDisplay(item)
  ]))
}

function humanize(key: string) {
  return key.replace(/([A-Z])/g, ' $1').replace(/[_-]+/g, ' ').trim()
}

function displayValue(value: unknown, key = ''): string {
  if (typeof value === 'number' && /pct|percent|utilization/i.test(key)) return `${value}%`
  if (typeof value === 'boolean') return value ? t('common.yes') : t('common.no')
  if (value == null || value === '') return '—'
  if (/At$/i.test(key) && typeof value === 'string') return formatDate(value)
  return String(value)
}

function quotaMeters(account: Account) {
  const specs = [
    ['utilization5hPct', 'poolDashboard.quota5h', 'reset5hAt'],
    ['utilization7dPct', 'poolDashboard.quota7d', 'reset7dAt'],
  ] as const
  return specs.flatMap(([key, label, resetKey]) => {
    if (account[key] == null || account[key] === '') return []
    const value = Number(account[key])
    return Number.isFinite(value) ? [{ key, label, resetKey, value: Math.max(0, Math.min(100, value)) }] : []
  })
}

function formatDate(value: unknown) {
  const date = new Date(String(value))
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString()
}

function pretty(value: unknown) { return JSON.stringify(sanitizeForDisplay(value), null, 2) }

async function loadUsage(fresh = false) {
  if (!activeGroup.value) return
  loading.value = true
  error.value = ''
  try {
    usageData.value = await poolDashboardAPI.usage(groupId.value, fresh)
  } catch (e) {
    error.value = extractApiErrorMessage(e, t('poolDashboard.genericLoadError'))
  } finally {
    loading.value = false
  }
}

async function traceRequest() {
  if (!activeGroup.value || !requestId.value) return
  traceLoading.value = true
  traceError.value = ''
  traceResult.value = null
  try {
    const result = await poolDashboardAPI.trace(groupId.value, { request_id: requestId.value, include_body: includeBody.value })
    traceResult.value = result
    const payload = (result.data as Record<string, any> | undefined) ?? result
    const traces = (payload.traces ?? (payload.trace as Record<string, any> | undefined)?.traces) as Array<Record<string, any>> | undefined
    traceResolvedId.value = String(payload.upstream_request_id ?? payload.request_id ?? payload.requestId ?? traces?.[0]?.requestId ?? '')
    traceWasMapped.value = payload.mapped_from_platform_request_id === true || Boolean(traceResolvedId.value && traceResolvedId.value !== requestId.value)
  } catch (e) {
    traceError.value = extractApiErrorMessage(e, t('poolDashboard.traceError'))
  } finally {
    traceLoading.value = false
  }
}

watch([groupId, activeGroup], async ([nextGroupId, nextGroup]) => {
  usageData.value = null
  traceResult.value = null
  traceError.value = ''
  traceResolvedId.value = ''
  traceWasMapped.value = false
  requestId.value = ''
  includeBody.value = false
  if (nextGroup && nextGroup.group_id === nextGroupId) await loadUsage()
}, { immediate: true })

onMounted(async () => {
  try {
    accessList.value = await poolDashboardAPI.access()
  } catch (e) {
    error.value = extractApiErrorMessage(e, t('poolDashboard.permissionError'))
  } finally {
    accessLoading.value = false
  }
})
</script>
