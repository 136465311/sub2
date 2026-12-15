<template>
  <BaseDialog :show="show" :title="t('poolDashboard.grantTitle', { group: groupName })" width="wide" @close="$emit('close')">
    <div class="space-y-4">
      <div class="rounded-xl border border-blue-200 bg-blue-50 p-4 text-sm text-blue-900 dark:border-blue-900/60 dark:bg-blue-950/30 dark:text-blue-200">
        {{ t('poolDashboard.grantHint') }}
      </div>
      <input v-model="search" class="input" type="search" :placeholder="t('poolDashboard.searchUsers')" />
      <div v-if="loading" class="py-12 text-center text-sm text-gray-500">{{ t('poolDashboard.loadingGrants') }}</div>
      <div v-else-if="error" class="rounded-lg bg-red-50 p-4 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</div>
      <div v-else-if="users.length" class="max-h-[55vh] overflow-y-auto rounded-xl border border-gray-200 dark:border-dark-600">
        <div v-for="user in users" :key="user.id" class="flex items-center gap-4 border-b border-gray-100 px-4 py-3 last:border-b-0 dark:border-dark-700">
          <input :id="`pool-user-${user.id}`" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" :checked="selected.has(user.id)" @change="toggleView(user.id)" />
          <label :for="`pool-user-${user.id}`" class="min-w-0 flex-1 cursor-pointer">
            <span class="block truncate text-sm font-medium text-gray-900 dark:text-white">{{ user.email }}</span>
            <span v-if="user.username" class="block truncate text-xs text-gray-500">{{ user.username }}</span>
          </label>
          <label class="flex cursor-pointer items-center gap-2 text-xs text-gray-600 dark:text-gray-300" :class="!selected.has(user.id) && 'opacity-40'">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" :disabled="!selected.has(user.id)" :checked="bodySelected.has(user.id)" @change="toggleBody(user.id)" />
            {{ t('poolDashboard.canViewBody') }}
          </label>
        </div>
      </div>
      <div v-else class="py-10 text-center text-sm text-gray-500">{{ t('poolDashboard.noMatches') }}</div>
      <div v-if="!loading && total > pageSize" class="flex items-center justify-center gap-3 text-xs text-gray-500">
        <button type="button" class="btn btn-secondary px-3 py-1.5" :disabled="page <= 1" @click="changePage(page - 1)">{{ t('poolDashboard.previousPage') }}</button>
        <span>{{ t('poolDashboard.pageInfo', { page, pages: Math.ceil(total / pageSize), total }) }}</span>
        <button type="button" class="btn btn-secondary px-3 py-1.5" :disabled="page >= Math.ceil(total / pageSize)" @click="changePage(page + 1)">{{ t('poolDashboard.nextPage') }}</button>
      </div>
      <p v-if="!loading && !error" class="text-xs text-gray-500">{{ t('poolDashboard.grantedCount', { viewCount: selected.size, bodyCount: bodySelected.size }) }}</p>
    </div>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="$emit('close')">{{ t('poolDashboard.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="saving || loading || Boolean(error)" @click="save">
          {{ saving ? t('poolDashboard.saving') : t('poolDashboard.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { adminAPI } from '@/api/admin'
import { poolDashboardAPI } from '@/api/poolDashboard'
import type { AdminUser } from '@/types'

const props = defineProps<{ show: boolean; groupId: number | null; groupName: string }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const users = ref<AdminUser[]>([])
const selected = ref(new Set<number>())
const bodySelected = ref(new Set<number>())
const search = ref('')
const loading = ref(false)
const saving = ref(false)
const error = ref('')

const page = ref(1)
const pageSize = 50
const total = ref(0)
let searchTimer: ReturnType<typeof setTimeout> | undefined

async function loadUserPage() {
  const usersPage = await adminAPI.users.list(page.value, pageSize, {
    role: 'user',
    search: search.value.trim() || undefined
  })
  users.value = usersPage.items
  total.value = usersPage.total
  page.value = usersPage.page
}

watch(() => [props.show, props.groupId] as const, async ([show, groupId]) => {
  if (!show || !groupId) return
  loading.value = true
  error.value = ''
  try {
    page.value = 1
    const [grantResponse] = await Promise.all([
      poolDashboardAPI.grants(groupId),
      loadUserPage()
    ])
    selected.value = new Set(grantResponse.users.map(x => x.user_id))
    bodySelected.value = new Set(grantResponse.users.filter(x => x.allow_body).map(x => x.user_id))
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('poolDashboard.readGrantsError')
  } finally {
    loading.value = false
  }
}, { immediate: true })

watch(search, () => {
  page.value = 1
  if (searchTimer) clearTimeout(searchTimer)
  if (props.show && props.groupId) {
    loading.value = true
    error.value = ''
    searchTimer = setTimeout(() => void loadUserPage().catch(e => {
      error.value = e instanceof Error ? e.message : t('poolDashboard.readUsersError')
    }).finally(() => { loading.value = false }), 250)
  }
})

function changePage(next: number) {
  if (!props.groupId || next < 1 || next > Math.ceil(total.value / pageSize)) return
  page.value = next
  loading.value = true
  void loadUserPage().catch(e => {
    error.value = e instanceof Error ? e.message : t('poolDashboard.readUsersError')
  }).finally(() => { loading.value = false })
}

function toggleView(id: number) {
  const next = new Set(selected.value)
  if (next.has(id)) {
    next.delete(id)
    const body = new Set(bodySelected.value)
    body.delete(id)
    bodySelected.value = body
  } else next.add(id)
  selected.value = next
}

function toggleBody(id: number) {
  const next = new Set(bodySelected.value)
  next.has(id) ? next.delete(id) : next.add(id)
  bodySelected.value = next
}

async function save() {
  if (!props.groupId) return
  saving.value = true
  error.value = ''
  try {
    await poolDashboardAPI.saveGrants(props.groupId, [...selected.value], [...bodySelected.value])
    window.dispatchEvent(new CustomEvent('pool-dashboard-access-updated'))
    emit('saved')
    emit('close')
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('poolDashboard.saveError')
  } finally {
    saving.value = false
  }
}

onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
})
</script>
