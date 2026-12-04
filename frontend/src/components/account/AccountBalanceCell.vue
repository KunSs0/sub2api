<template>
  <div class="flex h-6 min-w-[7rem] items-center gap-1">
    <HelpTooltip v-if="snapshot" width-class="w-64 max-w-[calc(100vw-2rem)]">
      <template #trigger>
        <span
          class="cursor-help border-b border-dotted border-gray-300 text-sm font-medium dark:border-dark-600"
          :class="valueClass"
        >
          {{ displayValue }}
        </span>
      </template>
      <div class="space-y-1 text-xs">
        <p v-if="snapshot.plan_name">{{ t('admin.accounts.balance.plan', { name: snapshot.plan_name }) }}</p>
        <p v-if="snapshot.quota_limit != null">
          {{ t('admin.accounts.balance.quota', { used: formatMoney(snapshot.quota_used), limit: formatMoney(snapshot.quota_limit) }) }}
        </p>
        <p v-if="snapshot.source">{{ t('admin.accounts.balance.source', { source: snapshot.source }) }}</p>
        <p v-if="snapshot.received_at">{{ t('admin.accounts.balance.updatedAt', { time: formatDate(snapshot.received_at) }) }}</p>
        <p v-if="snapshot.last_error" class="text-red-400">{{ t('admin.accounts.balance.error', { error: snapshot.last_error }) }}</p>
      </div>
    </HelpTooltip>
    <span v-else class="text-sm text-gray-400 dark:text-dark-500">—</span>
    <button
      type="button"
      class="inline-flex h-6 w-6 flex-shrink-0 items-center justify-center rounded text-blue-600 transition-colors hover:bg-blue-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
      :disabled="probing"
      :aria-label="t('admin.accounts.balance.refresh')"
      :title="t('admin.accounts.balance.refresh')"
      @click="$emit('refresh')"
    >
      <Icon name="refresh" size="xs" :class="{ 'animate-spin': probing }" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Account } from '@/types'

const props = withDefaults(defineProps<{
  account: Account
  probing?: boolean
}>(), {
  probing: false,
})

defineEmits<{
  (event: 'refresh'): void
}>()

const { t } = useI18n()

const snapshot = computed(() => props.account.extra?.upstream_balance)

function formatMoney(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) return '-'
  return `$${value.toFixed(2)}`
}

function formatDate(value?: string): string {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

const displayValue = computed(() => {
  const current = snapshot.value
  if (!current) return '—'
  if (current.status === 'ok' && typeof current.balance === 'number') {
    return formatMoney(current.balance)
  }
  if (current.status === 'failed') return t('admin.accounts.balance.failed')
  if (current.status === 'unsupported') return '—'
  return '—'
})

const valueClass = computed(() => {
  const current = snapshot.value
  if (!current || current.status !== 'ok' || typeof current.balance !== 'number') {
    return 'text-gray-400 dark:text-dark-500'
  }
  if (current.balance <= 0.5) return 'text-red-600 dark:text-red-400'
  if (current.balance <= 2) return 'text-amber-600 dark:text-amber-400'
  return 'text-gray-800 dark:text-gray-200'
})
</script>
