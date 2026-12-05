<template>
  <AppLayout>
    <div class="space-y-5">
      <RouterLink to="/admin/sub-services" class="text-sm font-medium text-primary-600 dark:text-primary-400">← {{ t('admin.subServices.title') }}</RouterLink>
      <header>
        <h1 class="text-2xl font-semibold">{{ t('checkIn.balanceGrants.title') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('checkIn.balanceGrants.description') }}</p>
      </header>
      <section class="card space-y-4 p-4 sm:p-6" :aria-label="t('checkIn.balanceGrants.title')">
        <form class="grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-4" @submit.prevent="applyFilters">
          <label><span class="input-label">{{ t('checkIn.account') }}</span><input v-model.trim="filters.user" class="input" inputmode="numeric" /></label>
          <label><span class="input-label">{{ t('checkIn.balanceGrants.cause') }}</span><select v-model="filters.cause" class="input">
            <option value="">{{ t('checkIn.balanceGrants.anyCause') }}</option>
            <option v-for="cause in activityGrantCauses" :key="cause" :value="cause">{{ causeLabel(cause) }}</option>
          </select></label>
          <label><span class="input-label">{{ t('checkIn.balanceGrants.sourceNo') }}</span><input v-model.trim="filters.source" class="input" maxlength="128" /></label>
          <div class="flex flex-wrap gap-2">
            <button class="btn btn-primary" :disabled="loading">{{ t('checkIn.filter') }}</button>
            <button type="button" class="btn btn-secondary" :disabled="loading" @click="load(page)">{{ t('common.refresh') }}</button>
          </div>
        </form>
        <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t(error) }}</p>
        <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
        <p v-else-if="!items.length && !error" class="text-sm text-gray-500">{{ t('checkIn.balanceGrants.empty') }}</p>
        <div v-if="items.length" class="overflow-x-auto">
          <table class="w-full whitespace-nowrap text-left text-sm">
            <thead class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <tr><th v-for="column in columns" :key="column" scope="col" class="px-3 py-2">{{ t(column) }}</th></tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="item in items" :key="item.id">
                <td class="px-3 py-2">{{ item.user_id }}</td>
                <td class="px-3 py-2" :title="item.cause">{{ causeLabel(item.cause) }}</td>
                <td class="px-3 py-2 font-mono">{{ item.source_no }}</td>
                <td class="px-3 py-2">{{ t(`checkIn.balanceGrants.${item.balance_type}`) }}</td>
                <td class="px-3 py-2 tabular-nums">{{ item.amount }}</td>
                <td class="px-3 py-2">{{ formatTime(item.granted_at) }}</td>
                <td class="px-3 py-2">{{ formatTime(item.expires_at) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <Pagination v-if="total > 0" :page="page" :total="total" :page-size="pageSize" :show-page-size-selector="false" @update:page="load" />
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { activityGrantCauses, listActivityBalanceGrants, type ActivityBalanceGrant, type ActivityBalanceGrantFilters } from '@/api/admin/subServices'
import Pagination from '@/components/common/Pagination.vue'
import AppLayout from '@/components/layout/AppLayout.vue'

const { t, te, locale } = useI18n()
const columns = ['checkIn.account', 'checkIn.balanceGrants.cause', 'checkIn.balanceGrants.sourceNo', 'checkIn.balanceGrants.balanceType', 'checkIn.balanceGrants.amount', 'checkIn.paidAt', 'checkIn.expires']
const filters = reactive({ user: '', cause: '', source: '' })
let applied: ActivityBalanceGrantFilters = {}
const items = ref<ActivityBalanceGrant[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const loading = ref(false)
const error = ref('')

function causeLabel(cause: string) {
  const key = `checkIn.balanceGrants.causes.${cause}`
  return te(key) ? t(key) : cause
}

function formatTime(value: string | null) {
  return value ? new Date(value).toLocaleString(locale.value) : '—'
}

async function load(next: number) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const result = await listActivityBalanceGrants({ ...applied, page: next, page_size: pageSize })
    items.value = result.items
    total.value = result.total
    page.value = result.page
  } catch {
    items.value = []
    total.value = 0
    error.value = 'checkIn.balanceGrants.error'
  } finally {
    loading.value = false
  }
}

function applyFilters() {
  if (loading.value) return
  if (filters.user && (!/^[1-9]\d*$/.test(filters.user) || filters.user.length > 19 || (filters.user.length === 19 && filters.user > '9223372036854775807'))) {
    error.value = 'checkIn.errors.account'
    return
  }
  applied = { user_id: filters.user || undefined, cause: filters.cause || undefined, source_no: filters.source || undefined }
  void load(1)
}

onMounted(() => void load(1))
</script>
