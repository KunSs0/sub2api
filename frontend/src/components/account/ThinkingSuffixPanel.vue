<template>
  <div
    v-if="rows.length > 0"
    class="mt-3 rounded-lg border border-gray-200 p-3 dark:border-dark-600"
    data-testid="thinking-suffix-panel"
  >
    <p class="text-xs font-medium text-gray-700 dark:text-gray-300">
      {{ t('admin.accounts.thinkingSuffix.title') }}
    </p>
    <p class="mb-2 text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.thinkingSuffix.hint') }}
    </p>
    <div
      v-for="row in rows"
      :key="row.from"
      class="flex flex-wrap items-center justify-between gap-2 py-1"
    >
      <span class="min-w-0 truncate font-mono text-xs text-gray-700 dark:text-gray-300">
        {{ row.from }}
      </span>
      <div class="flex shrink-0 items-center gap-2">
        <label class="inline-flex items-center gap-1 text-xs text-gray-600 dark:text-gray-400">
          <input
            v-model="row.thinkingSuffix"
            type="checkbox"
            class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
          />
          {{ t('admin.accounts.thinkingSuffix.enable') }}
        </label>
        <select
          v-model="row.thinkingLevel"
          :disabled="!row.thinkingSuffix"
          :aria-label="t('admin.accounts.thinkingSuffix.defaultLevel')"
          class="input !w-auto !py-1 text-xs disabled:opacity-50"
        >
          <option value="low">{{ t('admin.accounts.thinkingSuffix.levelLow') }}</option>
          <option value="medium">{{ t('admin.accounts.thinkingSuffix.levelMedium') }}</option>
          <option value="high">{{ t('admin.accounts.thinkingSuffix.levelHigh') }}</option>
        </select>
        <span class="text-xs text-gray-400 dark:text-gray-500">
          {{ t('admin.accounts.thinkingSuffix.defaultLevel') }}
        </span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ModelMappingEntry } from '@/composables/useModelWhitelist'

const props = defineProps<{
  mappings: ModelMappingEntry[]
}>()

const { t } = useI18n()

const rows = computed(() => props.mappings.filter((mapping) => mapping.from.trim() !== ''))
</script>
