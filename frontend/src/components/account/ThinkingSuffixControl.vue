<template>
  <span v-if="mapping.from.trim() && mapping.to.trim()" class="flex shrink-0 items-center gap-1">
    <label
      class="inline-flex cursor-pointer items-center gap-1 whitespace-nowrap text-xs text-gray-600 dark:text-gray-400"
      :title="t('admin.accounts.thinkingSuffix.hint')"
    >
      <input
        v-model="mapping.thinkingSuffix"
        type="checkbox"
        class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
      />
      {{ t('admin.accounts.thinkingSuffix.inlineLabel') }}
    </label>
    <select
      v-if="mapping.thinkingSuffix"
      v-model="mapping.thinkingLevel"
      :aria-label="t('admin.accounts.thinkingSuffix.defaultLevel')"
      class="input !w-auto !py-1 text-xs"
    >
      <option value="low">low</option>
      <option value="medium">medium</option>
      <option value="high">high</option>
    </select>
  </span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ModelMappingEntry } from '@/composables/useModelWhitelist'

defineProps<{
  mapping: ModelMappingEntry
}>()

const { t } = useI18n()
</script>
