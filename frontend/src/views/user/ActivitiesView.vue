<template>
  <AppLayout>
    <div class="space-y-4">
      <h1 class="text-2xl font-semibold">{{ t('checkIn.activities') }}</h1>
      <div v-if="activity.failed && !activity.status" class="card flex flex-wrap items-center gap-3 p-5 text-sm" role="alert">
        {{ t('checkIn.errors.load') }} <button class="btn btn-secondary btn-sm" @click="activity.refresh('list')">{{ t('common.refresh') }}</button>
      </div>
      <p v-else-if="activity.loading && !activity.status" role="status">{{ t('common.loading') }}</p>
      <RouterLink v-else-if="activity.status?.available" to="/activities/check-in" class="card block max-w-2xl space-y-2 p-5 transition-colors hover:border-primary-400">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-lg font-semibold">{{ t('checkIn.title') }}</h2>
          <span class="rounded bg-primary-50 px-2 py-1 text-xs font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">{{ t('checkIn.active') }}</span>
        </div>
        <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.description') }}</p>
        <p v-if="activity.status.signed_today" class="text-sm text-emerald-700 dark:text-emerald-300">{{ t('checkIn.signedToday') }}</p>
        <p v-else-if="!activity.status.can_sign" class="text-sm text-amber-700 dark:text-amber-300">{{ t(`checkIn.${checkInReason(activity.status)}`) }}</p>
      </RouterLink>
      <p v-else class="card p-5 text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.noActivities') }}</p>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useCheckInStore } from '@/stores/checkIn'
import { checkInReason } from '@/utils/checkIn'

const { t } = useI18n()
const activity = useCheckInStore()
void activity.refresh('list')
</script>
