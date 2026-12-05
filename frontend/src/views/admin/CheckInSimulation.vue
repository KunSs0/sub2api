<template>
  <section class="card space-y-4 p-4 sm:p-6">
    <h2 class="text-lg font-semibold">{{ t('checkIn.simulate') }}</h2>
    <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.simulationHint') }}</p>
    <p v-if="hasDailyMinimum" class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.simulationDailySpendHint') }}</p>
    <div class="flex flex-wrap gap-2">
      <button v-for="preset in presets" :key="preset.key" type="button" class="btn btn-secondary btn-sm" @click="applyPreset(preset.key)">{{ t(`checkIn.${preset.label}`) }}</button>
    </div>
    <form class="space-y-4" @submit.prevent="run">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-gray-200 dark:border-dark-700"><tr>
            <th v-for="field in ['signDay', 'signed', 'previousDaySpend']" :key="field" scope="col" class="px-3 py-2">{{ t(`checkIn.${field}`) }}</th>
            <th v-if="hasDailyMinimum" scope="col" class="px-3 py-2">{{ t('checkIn.currentDaySpend') }}</th>
          </tr></thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="(entry, index) in days" :key="index">
              <th scope="row" class="px-3 py-2 font-medium">{{ t(`checkIn.weekdays.${weekDays[index]}`) }}</th>
              <td class="px-3 py-2"><input v-model="entry.signed" type="checkbox" :aria-label="`${t(`checkIn.weekdays.${weekDays[index]}`)} · ${t('checkIn.signed')}`" /></td>
              <td class="px-3 py-2"><input v-model="entry.spend" class="input max-w-40" inputmode="decimal" :aria-label="`${t(`checkIn.weekdays.${weekDays[index]}`)} · ${t('checkIn.previousDaySpend')}`" /></td>
              <td v-if="hasDailyMinimum" class="px-3 py-2"><input v-model="entry.todaySpend" class="input max-w-40" inputmode="decimal" :aria-label="`${t(`checkIn.weekdays.${weekDays[index]}`)} · ${t('checkIn.currentDaySpend')}`" /></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="flex flex-wrap items-end gap-3">
        <label><span class="input-label">{{ t('checkIn.sampleWeek') }}</span><input v-model="sampleWeek" class="input" type="date" required /></label>
        <label><span class="input-label">{{ t('checkIn.seed') }}</span><input v-model.trim="seed" class="input" inputmode="numeric" /></label>
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="newSample">{{ t('checkIn.newSample') }}</button>
        <button class="btn btn-primary" :disabled="loading">{{ t('checkIn.run') }}</button>
      </div>
    </form>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t(`checkIn.errors.${error}`) }}</p>
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-if="visibleResult" class="space-y-3" aria-live="polite">
      <div class="overflow-x-auto">
        <table class="w-full whitespace-nowrap text-left text-sm">
          <thead class="border-b border-gray-200 dark:border-dark-700"><tr>
            <th v-for="field in ['signDay', 'ordinal', 'spendDate', 'spend', 'fixed', 'incentive', 'payout']" :key="field" scope="col" class="px-3 py-2">{{ t(`checkIn.${field}`) }}</th>
          </tr></thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="(entry, index) in visibleResult.days" :key="index">
              <th scope="row" class="px-3 py-2 font-medium">{{ t(`checkIn.weekdays.${weekDays[index]}`) }}</th>
              <td class="px-3 py-2">{{ entry.signed ? entry.ordinal : t(entry.spend_blocked ? 'checkIn.spendBlocked' : 'checkIn.missed') }}</td>
              <td class="px-3 py-2">{{ entry.spend_date || '—' }}</td>
              <td class="px-3 py-2">{{ formatCheckInMoney(entry.spend_cents) }}</td>
              <td class="px-3 py-2">{{ formatCheckInMoney(entry.fixed_cents) }}</td>
              <td class="px-3 py-2">{{ formatCheckInMoney(entry.incentive_cents) }}</td>
              <td class="px-3 py-2">{{ entry.payout_date || '—' }}</td>
            </tr>
          </tbody>
          <tfoot class="border-t border-gray-200 font-semibold dark:border-dark-700"><tr>
            <th colspan="4" scope="row" class="px-3 py-2">{{ t('checkIn.totals') }}</th>
            <td class="px-3 py-2">{{ formatCheckInMoney(visibleResult.fixed_total_cents) }}</td>
            <td class="px-3 py-2">{{ formatCheckInMoney(visibleResult.incentive_total_cents) }}</td>
            <td />
          </tr></tfoot>
        </table>
      </div>
      <p v-if="visibleResult.amounts_cents?.length" class="text-sm"><strong>{{ t('checkIn.sampleAmounts') }}:</strong> {{ visibleResult.amounts_cents.map(formatCheckInMoney).join(' / ') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { checkInApi, type SimulationDay, type SimulationResult } from '@/api/checkIn'
import { addBusinessDays, formatCheckInMoney, formatHundredths, isSimulationMonday, maxMoneyCents, parseHundredths, presetDays, validateCheckInDraft, weekDays, type CheckInDraft, type Preset } from '@/utils/checkIn'

const props = defineProps<{ draft: CheckInDraft }>()
const { t } = useI18n()
const presets = [{ key: 'full', label: 'full' }, { key: 'missed', label: 'missedPreset' }, { key: 'boundary', label: 'boundary' }] as const
const dailyMinimum = computed(() => parseHundredths(props.draft.min_daily_spend_cents) ?? 0)
const hasDailyMinimum = computed(() => dailyMinimum.value > 0)
const buildDays = (preset: Preset) => presetDays(preset, parseHundredths(props.draft.threshold_cents) ?? 0).map((day, index) => ({
  signed: day.signed,
  spend: formatHundredths(day.spend_cents),
  todaySpend: formatHundredths(preset === 'boundary' && index === 0 ? Math.max(0, dailyMinimum.value - 1) : dailyMinimum.value),
}))
const days = ref(buildDays('full'))
const seed = ref('1')
const today = new Date()
const sampleWeek = ref(addBusinessDays(today.toISOString().slice(0, 10), -((today.getUTCDay() + 6) % 7)))
const result = ref<{ fingerprint: string; data: SimulationResult }>()
const loading = ref(false)
const error = ref('')
const fingerprint = computed(() => JSON.stringify([props.draft, days.value, seed.value, sampleWeek.value]))
const visibleResult = computed(() => result.value?.fingerprint === fingerprint.value ? result.value.data : undefined)

function applyPreset(preset: Preset) {
  days.value = buildDays(preset)
}

function newSample() {
  const candidate = crypto.getRandomValues(new Uint32Array(1))[0]
  seed.value = String(candidate === Number(seed.value) ? candidate + 1 : candidate)
  void run()
}

async function run() {
  if (loading.value) return
  error.value = ''
  const validated = validateCheckInDraft(props.draft)
  if ('error' in validated) { error.value = validated.error; return }
  if (!isSimulationMonday(sampleWeek.value)) { error.value = 'sampleWeek'; return }
  const inputs: SimulationDay[] = []
  for (const day of days.value) {
    const spend = parseHundredths(day.spend)
    const todaySpend = hasDailyMinimum.value ? parseHundredths(day.todaySpend) : 0
    if (spend === null || spend > maxMoneyCents || todaySpend === null || todaySpend > maxMoneyCents) { error.value = 'spend'; return }
    inputs.push({ signed: day.signed, spend_cents: spend, ...(hasDailyMinimum.value ? { today_spend_cents: todaySpend } : {}) })
  }
  const seedValue = Number(seed.value)
  if (!/^-?\d+$/.test(seed.value) || !Number.isSafeInteger(seedValue)) { error.value = 'seed'; return }
  const submitted = fingerprint.value
  loading.value = true
  try {
    const data = await checkInApi.simulate({ config: validated.config, days: inputs, seed: seedValue, week_start: sampleWeek.value })
    result.value = { fingerprint: submitted, data }
  } catch {
    error.value = 'simulation'
  } finally {
    loading.value = false
  }
}
</script>
