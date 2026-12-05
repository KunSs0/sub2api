<template>
  <section class="card space-y-4 p-4 sm:p-6">
    <div class="flex items-center justify-between gap-3">
      <h2 class="text-lg font-semibold">{{ t('checkIn.rewards') }}</h2>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load(page)">{{ t('common.refresh') }}</button>
    </div>
    <form v-if="admin" class="grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-5" @submit.prevent="applyFilters">
      <label><span class="input-label">{{ t('checkIn.accountFilter') }}</span><input v-model.trim="filters.user" class="input" /></label>
      <label><span class="input-label">{{ t('checkIn.signDate') }}</span><input v-model="filters.date" class="input" type="date" /></label>
      <label><span class="input-label">{{ t('checkIn.type') }}</span><select v-model="filters.kind" class="input">
        <option value="">{{ t('checkIn.anyKind') }}</option>
        <option v-for="kind in rewardKinds" :key="kind" :value="kind">{{ t(`checkIn.${kind}`) }}</option>
      </select></label>
      <label><span class="input-label">{{ t('checkIn.status') }}</span><select v-model="filters.status" class="input">
        <option value="">{{ t('checkIn.anyStatus') }}</option>
        <option v-for="status in rewardStatuses" :key="status" :value="status">{{ t(`checkIn.statuses.${status}`) }}</option>
      </select></label>
      <button class="btn btn-primary" :disabled="loading">{{ t('checkIn.filter') }}</button>
    </form>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t(`checkIn.errors.${error}`) }}</p>
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <p v-else-if="!items.length && !error" class="text-sm text-gray-500">{{ t('checkIn.noRewards') }}</p>
    <div v-if="items.length" class="overflow-x-auto">
      <table class="w-full whitespace-nowrap text-left text-sm">
        <thead class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-gray-400"><tr>
          <th v-if="admin" scope="col" class="px-3 py-2">{{ t('admin.usage.user') }}</th>
          <th v-for="field in columns" :key="field" scope="col" class="px-3 py-2">{{ t(`checkIn.${field}`) }}</th>
        </tr></thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
          <tr v-for="item in items" :key="`${item.user_id}:${item.date}:${item.kind}`">
            <td v-if="admin" class="px-3 py-2">
              <button
                type="button"
                class="font-medium text-primary-600 underline decoration-dashed underline-offset-2 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
                :title="t('admin.usage.clickToViewBalance')"
                aria-haspopup="dialog"
                @click="emit('userClick', item.user_id)"
              >
                {{ item.user_email || `#${item.user_id}` }}
              </button>
              <span v-if="item.user_email" class="ml-1 text-gray-500 dark:text-gray-400">#{{ item.user_id }}</span>
            </td>
            <td class="px-3 py-2">{{ item.date }}</td>
            <td class="px-3 py-2">{{ item.kind === 'incentive' ? (item.spend_date || '—') : '—' }}</td>
            <td class="px-3 py-2">{{ t(`checkIn.${item.kind}`) }}</td>
            <td class="px-3 py-2">{{ t(`checkIn.statuses.${item.status}`) }}</td>
            <td class="px-3 py-2 tabular-nums">{{ item.kind === 'incentive' ? formatCheckInMoney(item.spend_cents) : '—' }}</td>
            <td class="px-3 py-2 tabular-nums">{{ formatCheckInMoney(item.amount_cents) }}</td>
            <td v-if="admin" class="px-3 py-2">{{ item.config_version }}</td>
            <td class="px-3 py-2">{{ formatDateTime(item.paid_at) }}</td>
            <td class="px-3 py-2">{{ formatDateTime(item.expires_at) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <Pagination v-if="total > 0" :page="page" :total="total" :page-size="pageSize" :show-page-size-selector="false" @update:page="load" />
  </section>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { checkInApi, rewardKinds, rewardStatuses, type AdminRewardFilters, type CheckInReward, type RewardKind, type RewardStatus } from '@/api/checkIn'
import Pagination from '@/components/common/Pagination.vue'
import { formatCheckInMoney } from '@/utils/checkIn'

const props = defineProps<{ admin?: boolean; refreshKey?: number; accountId?: number }>()
const emit = defineEmits<{ userClick: [userId: number] }>()
const { t, locale } = useI18n()
const columns = computed(() => ['signDate', 'spendDate', 'type', 'status', 'spend', 'amount', ...(props.admin ? ['version'] : []), 'paidAt', 'expires'])
const filters = reactive({ user: '', date: '', kind: '' as RewardKind | '', status: '' as RewardStatus | '' })
let applied: AdminRewardFilters = {}
let sequence = 0
const items = ref<CheckInReward[]>([])
const loading = ref(false)
const error = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

function formatDateTime(value: string | null) {
  if (!value) return '—'
  const date = new Date(value)
  // Go's zero time may be serialized instead of null for unpaid records.
  return Number.isNaN(date.getTime()) || value.startsWith('0001-') ? '—' : date.toLocaleString(locale.value)
}

async function load(next: number) {
  if (!props.admin && props.accountId == null) return
  const request = ++sequence
  loading.value = true
  error.value = ''
  const params = { page: next, page_size: pageSize.value }
  try {
    const result = await (props.admin ? checkInApi.adminRewards({ ...params, ...applied }) : checkInApi.rewards(params))
    if (request !== sequence) return
    items.value = result.items ?? []
    total.value = result.total
    page.value = result.page
    pageSize.value = result.page_size
  } catch {
    if (request === sequence) error.value = 'rewards'
  } finally {
    if (request === sequence) loading.value = false
  }
}

function applyFilters() {
  const user = filters.user
  const userId = /^\d+$/.test(user) ? Number(user) : 0
  const email = /^[^\s@]+@[^\s@]+$/.test(user) ? user : undefined
  if (user && !email && (!Number.isSafeInteger(userId) || userId < 1)) {
    error.value = 'accountFilter'
    return
  }
  applied = { user_id: userId || undefined, user_email: email, date: filters.date || undefined, kind: filters.kind || undefined, status: filters.status || undefined }
  void load(1)
}

watch(() => props.accountId, () => {
  ++sequence
  items.value = []
  total.value = 0
  page.value = 1
  error.value = ''
  loading.value = false
  void load(1)
}, { immediate: true })
watch(() => props.refreshKey, () => void load(1))
</script>
