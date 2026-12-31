<template>
  <nav class="flex flex-wrap gap-2 border-b border-gray-200 pb-3 dark:border-dark-700" :aria-label="t('nav.profitAnalysis')" data-test="profit-page-nav">
    <RouterLink v-for="item in pages" :key="item.key" :to="item.path" :aria-current="active === item.key ? 'page' : undefined" class="rounded-lg px-4 py-2 text-sm font-medium transition-colors" :class="active === item.key ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/20 dark:text-primary-300' : 'text-gray-500 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-dark-700'">{{ t(item.label) }}</RouterLink>
  </nav>
</template>

<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
defineProps<{ active: 'overview' | 'recalculate' | 'reference' }>()
const { t } = useI18n()
const pages = [
  { key: 'overview', path: '/admin/profit-analysis', label: 'admin.profitWorkbench.overview' },
  { key: 'recalculate', path: '/admin/profit-recalculation', label: 'admin.profitWorkbench.recalculate' },
  { key: 'reference', path: '/admin/profit-calculator', label: 'admin.profitWorkbench.reference' }
] as const
</script>
