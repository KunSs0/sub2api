<template>
  <AppLayout>
    <div class="space-y-5">
      <RouterLink to="/activities" class="text-sm font-medium text-primary-600 dark:text-primary-400">← {{ t('checkIn.activities') }}</RouterLink>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold">{{ t('checkIn.title') }}</h1>
        <button v-if="activity.accountId != null" class="btn btn-secondary btn-sm" :disabled="activity.loading || activity.signing" @click="activity.refresh('detail')">{{ t('common.refresh') }}</button>
      </div>
      <p v-if="activity.failed" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('checkIn.errors.load') }}</p>
      <p v-else-if="activity.loading && !status" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="activity.accountId == null || !status" class="card p-5 text-sm">{{ t('checkIn.unavailable') }}</p>

      <template v-if="status">
        <section class="card space-y-4 p-4 sm:p-6">
          <div class="flex flex-wrap items-start justify-between gap-4">
            <div class="space-y-2">
              <h2 class="text-lg font-semibold">{{ t('checkIn.progress', { count: status.signed_count }) }}</h2>
              <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.weeklyReset') }}</p>
              <p v-if="resetLabel" class="text-xs text-gray-500 dark:text-gray-400">{{ t('checkIn.resetAt', { date: resetLabel }) }}</p>
            </div>
            <button v-if="status.available || status.signed_today" type="button" class="btn btn-primary" :disabled="!activity.showDot || activity.signing" @click="sign">{{ t(status.signed_today ? 'checkIn.signedToday' : 'checkIn.sign') }}</button>
          </div>
          <p v-if="dailySpendProgress" role="status" class="text-sm" :class="status.can_sign ? 'text-gray-500 dark:text-gray-400' : 'text-amber-700 dark:text-amber-300'">{{ dailySpendProgress }}</p>
          <p v-else-if="!status.available || (!status.can_sign && !status.signed_today)" role="status" class="text-sm text-amber-700 dark:text-amber-300">{{ t(`checkIn.${checkInReason(status)}`) }}</p>
          <p v-if="signError && status.reason !== 'insufficient_spend'" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('checkIn.errors.sign') }}</p>
          <p v-if="status.incentive_enabled" class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.settlementHint') }}</p>
          <ol v-if="status.week_start" class="grid grid-cols-2 gap-2 sm:grid-cols-7">
            <li v-for="entry in calendar" :key="entry.date" class="rounded-lg border p-2 text-center text-sm" :class="entry.state === 'signed' ? 'border-emerald-300 bg-emerald-50 text-emerald-800 dark:border-emerald-700 dark:bg-emerald-950 dark:text-emerald-200' : entry.state === 'today' ? 'border-primary-400 text-primary-700 dark:text-primary-300' : 'border-gray-200 text-gray-500 dark:border-dark-700 dark:text-gray-400'" :aria-current="entry.date === status.date ? 'date' : undefined">
              <span class="block font-medium">{{ t(`checkIn.weekdays.${entry.day}`) }}</span>
              <time :datetime="entry.date" class="block text-xs">{{ entry.date.slice(5) }}</time>
              <span class="mt-1 block text-xs">{{ t(`checkIn.${entry.state}`) }}</span>
            </li>
          </ol>
          <p class="text-sm">{{ t('checkIn.availableCredit') }}: <strong>{{ formatCheckInMoney(status.credit_available_cents) }}</strong></p>
          <p v-if="!status.available" class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.priorRewards') }}</p>
        </section>
      </template>
      <CheckInRewards v-if="activity.accountId != null" :account-id="activity.accountId" :refresh-key="activity.rewardRevision" />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import CheckInRewards from '@/components/common/CheckInRewards.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useCheckInStore } from '@/stores/checkIn'
import { addBusinessDays, checkInReason, formatCheckInMoney, weekDays } from '@/utils/checkIn'

const { t, locale } = useI18n()
const activity = useCheckInStore()
onBeforeUnmount(activity.openDetail())
const status = computed(() => activity.status)
const dailySpendProgress = computed(() => {
  const value = status.value
  const minimum = value?.min_daily_spend_cents ?? 0
  if (!value?.available || value.signed_today || minimum === 0 || (!value.can_sign && value.reason !== 'insufficient_spend')) return ''
  return t('checkIn.dailySpendProgress', { spent: formatCheckInMoney(value.today_spend_cents), minimum: formatCheckInMoney(minimum) })
})
const signError = ref(false)
const calendar = computed(() => {
  const value = status.value
  if (!value?.week_start) return []
  const signed = new Set(value.signed_dates ?? [])
  return weekDays.map((day, offset) => {
    const date = addBusinessDays(value.week_start, offset)
    return { day, date, state: (signed.has(date) || date === value.date && value.signed_today) ? 'signed' : date < value.date && value.available ? 'missed' : date === value.date ? 'today' : 'upcoming' }
  })
})
const resetLabel = computed(() => {
  const raw = status.value?.next_reset_at
  if (!raw || raw.startsWith('0001-') || !Number.isFinite(Date.parse(raw))) return ''
  return new Date(raw).toLocaleString(locale.value)
})

watch(() => [activity.accountId, status.value?.date, status.value?.signed_today, status.value?.reason], () => { signError.value = false })

async function sign() {
  const account = activity.accountId
  signError.value = false
  if (!await activity.sign() && activity.accountId === account) signError.value = true
}
</script>
