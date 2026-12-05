<template>
  <AppLayout>
    <div class="space-y-5">
      <RouterLink to="/admin/sub-services" class="text-sm font-medium text-primary-600 dark:text-primary-400">← {{ t('admin.subServices.title') }}</RouterLink>
      <h1 class="text-2xl font-semibold">{{ t('checkIn.title') }}</h1>
      <nav class="flex flex-wrap gap-2" :aria-label="t('checkIn.title')">
        <RouterLink v-for="section in sections" :key="section" :to="{ query: section === 'config' ? {} : { tab: section } }" class="btn btn-sm" :class="tab === section ? 'btn-primary' : 'btn-secondary'" :aria-current="tab === section ? 'page' : undefined">{{ t(`checkIn.${section}`) }}</RouterLink>
      </nav>

      <CheckInRewards v-if="visitedRewards" v-show="tab === 'rewards'" admin @user-click="openUserDetails" />
      <template v-if="tab !== 'rewards'">
        <p v-if="loading && !state" role="status">{{ t('common.loading') }}</p>
        <div v-if="loadError" role="alert" class="flex items-center gap-3 text-sm text-red-600 dark:text-red-400">
          {{ t('checkIn.errors.load') }} <button class="btn btn-secondary btn-sm" @click="load">{{ t('common.refresh') }}</button>
        </div>
      </template>

      <div v-if="state && draft" v-show="tab === 'config'" class="space-y-4">
        <p v-if="state.budget_alert" role="status" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950 dark:text-amber-200">{{ t('checkIn.budgetWarning') }}</p>
        <form class="card space-y-4 p-4 sm:p-6" @submit.prevent="save">
          <h2 class="text-lg font-semibold">{{ t('checkIn.draft') }}</h2>
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.draftHint') }}</p>
          <fieldset :disabled="saving" class="space-y-4">
            <label class="flex items-center gap-2"><input v-model="draft.enabled" type="checkbox" />{{ t('checkIn.enabled') }}</label>
            <div class="grid gap-3 sm:grid-cols-2">
              <label><span class="input-label">{{ t('checkIn.audience') }}</span><select v-model="draft.audience" class="input"><option value="all">{{ t('checkIn.all') }}</option><option value="recharged">{{ t('checkIn.recharged') }}</option></select></label>
              <label>
                <span class="input-label">{{ t('checkIn.minDailySpend') }}</span>
                <input v-model="draft.min_daily_spend_cents" inputmode="decimal" class="input" />
                <span class="input-hint">{{ t('checkIn.minDailySpendHint') }}</span>
              </label>
            </div>
            <div v-for="group in rewardGroups" :key="group.toggle" class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700">
              <label class="flex items-center gap-2"><input v-model="draft[group.toggle]" type="checkbox" />{{ t(`checkIn.${group.label}`) }}</label>
              <div class="grid gap-3 sm:grid-cols-3">
                <label v-for="[field, label] in group.fields" :key="field">
                  <span class="input-label">{{ t(`checkIn.${label}`) }}</span>
                  <input v-model="draft[field]" inputmode="decimal" class="input" />
                  <span v-if="field === 'weekly_reward_cents'" class="input-hint">{{ t('checkIn.weeklyHint') }}</span>
                </label>
              </div>
            </div>
            <div class="grid gap-3 border-t border-gray-200 pt-4 dark:border-dark-700 sm:grid-cols-2">
              <label><span class="input-label">{{ t('checkIn.budget') }}</span><input v-model="draft.budget_alert_cents" inputmode="decimal" class="input" /><span class="input-hint">{{ t('checkIn.budgetHint') }}</span></label>
              <p class="input-hint">{{ t('checkIn.mainBalanceHint') }}</p>
            </div>
          </fieldset>
          <div class="flex flex-wrap items-center gap-3">
            <button class="btn btn-primary" :disabled="saving">{{ t('common.save') }}</button>
            <p v-if="saveError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t(`checkIn.errors.${saveError}`) }}</p>
            <p v-else-if="saved" role="status" class="text-sm text-emerald-700 dark:text-emerald-300">{{ t('checkIn.saved', { status: t(state.enabled ? 'common.enabled' : 'common.disabled') }) }}</p>
          </div>
        </form>
      </div>

      <CheckInSimulation v-if="draft" v-show="tab === 'simulate'" :draft="draft" />
    </div>
  </AppLayout>
  <UserBalanceHistoryModal
    :show="selectedUser !== null"
    :user="selectedUser"
    :hide-actions="true"
    @close="closeUserDetails"
  />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { adminAPI } from '@/api/admin'
import { checkInApi, type CheckInConfigState } from '@/api/checkIn'
import UserBalanceHistoryModal from '@/components/admin/user/UserBalanceHistoryModal.vue'
import CheckInRewards from '@/components/common/CheckInRewards.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import { useCheckInStore } from '@/stores/checkIn'
import type { AdminUser } from '@/types'
import { toCheckInDraft, validateCheckInDraft, type CheckInDraft } from '@/utils/checkIn'
import CheckInSimulation from './CheckInSimulation.vue'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const activity = useCheckInStore()
const sections = ['config', 'simulate', 'rewards'] as const
const tab = computed(() => route.query.tab === 'simulate' || route.query.tab === 'rewards' ? route.query.tab : 'config')
const visitedRewards = ref(false)
const selectedUser = ref<AdminUser | null>(null)
let userDetailsRequest = 0
const state = ref<CheckInConfigState>()
const draft = ref<CheckInDraft>()
const loading = ref(false)
const saving = ref(false)
const saved = ref(false)
const loadError = ref(false)
const saveError = ref('')
const rewardGroups = [
  { toggle: 'fixed_enabled', label: 'fixedOn', fields: [['weekly_reward_cents', 'weeklyInput'], ['min_reward_cents', 'min'], ['max_reward_cents', 'max']] },
  { toggle: 'incentive_enabled', label: 'incentiveOn', fields: [['threshold_cents', 'threshold'], ['rebate_bps', 'rate']] },
] as const

function applyState(value: CheckInConfigState) {
  state.value = value
  draft.value = toCheckInDraft({ ...value.current, enabled: value.enabled })
}

async function load() {
  if (loading.value) return
  loading.value = true
  loadError.value = false
  try {
    applyState(await checkInApi.config())
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!draft.value || saving.value) return
  saved.value = false
  saveError.value = ''
  const result = validateCheckInDraft(draft.value)
  if ('error' in result) { saveError.value = result.error; return }
  saving.value = true
  try {
    applyState(await checkInApi.saveConfig(result.config))
    saved.value = true
    activity.refreshAfterConfigSave()
  } catch {
    saveError.value = 'save'
  } finally {
    saving.value = false
  }
}

async function openUserDetails(userId: number) {
  if (tab.value !== 'rewards' || selectedUser.value) return
  const request = ++userDetailsRequest
  try {
    const user = await adminAPI.users.getById(userId, true)
    if (request === userDetailsRequest) selectedUser.value = user
  } catch {
    if (request === userDetailsRequest) appStore.showError(t('admin.usage.failedToLoadUser'))
  }
}

function closeUserDetails() {
  ++userDetailsRequest
  selectedUser.value = null
}

watch(tab, value => {
  if (value === 'rewards') {
    visitedRewards.value = true
  } else {
    closeUserDetails()
    if (!state.value) void load()
  }
}, { immediate: true })
onBeforeUnmount(closeUserDetails)
</script>
