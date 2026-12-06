<template>
  <div class="card p-4">
    <div class="mb-4 flex items-center justify-between gap-3">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ title || t('usage.accountUsageDistribution') }}
      </h3>
      <div
        v-if="showMetricToggle"
        class="inline-flex rounded-lg border border-gray-200 bg-gray-50 p-0.5 dark:border-dark-700 dark:bg-dark-800"
      >
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="metric === 'tokens'
            ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
            : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
          @click="emit('update:metric', 'tokens')"
        >
          {{ t('admin.dashboard.metricTokens') }}
        </button>
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="metric === 'actual_cost'
            ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
            : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
          @click="emit('update:metric', 'actual_cost')"
        >
          {{ t('admin.dashboard.metricActualCost') }}
        </button>
      </div>
    </div>
    <div v-if="loading" class="flex h-48 items-center justify-center">
      <LoadingSpinner />
    </div>
    <div v-else-if="displayGroups.length > 0 && chartData" class="flex flex-col items-center gap-4 sm:flex-row sm:gap-6">
      <div class="h-48 w-48 shrink-0">
        <Doughnut :data="chartData" :options="doughnutOptions" />
      </div>
      <div class="max-h-48 w-full min-w-0 flex-1 overflow-auto">
        <table class="w-full text-xs">
          <thead>
            <tr class="text-gray-500 dark:text-gray-400">
              <th class="pb-2 text-left">{{ t('admin.dashboard.group') }}</th>
              <th class="pb-2 text-right">{{ t('admin.dashboard.requests') }}</th>
              <th class="pb-2 text-right">{{ t('admin.dashboard.tokens') }}</th>
              <th class="pb-2 text-right">{{ t('admin.dashboard.actual') }}</th>
              <th v-if="showAccountCost" class="pb-2 text-right">{{ t('admin.dashboard.accountCost') }}</th>
              <th class="pb-2 text-right">{{ t('usage.upstreamCost') }}</th>
              <th class="pb-2 text-right">{{ t('admin.dashboard.standard') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="group in displayGroups" :key="group.group_id">
              <tr
                class="border-t border-gray-100 transition-colors dark:border-dark-700"
                :class="group.group_id > 0 ? 'cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-700/40' : ''"
                @click="group.group_id > 0 && toggleBreakdown(group.group_id)"
              >
                <td
                  class="max-w-[100px] truncate py-1.5 font-medium"
                  :class="group.group_id > 0 ? 'text-blue-600 hover:text-blue-800 dark:text-blue-400 dark:hover:text-blue-300' : 'text-gray-900 dark:text-white'"
                  :title="group.group_name || String(group.group_id)"
                >
                  <span class="inline-flex items-center gap-1">
                    <svg v-if="group.group_id > 0 && expandedKey === group.group_id" class="h-3 w-3 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
                    <svg v-else-if="group.group_id > 0" class="h-3 w-3 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg>
                    {{ group.group_name || t('admin.dashboard.noGroup') }}
                  </span>
                </td>
                <td class="py-1.5 text-right text-gray-600 dark:text-gray-400">
                  {{ formatNumber(group.requests) }}
                </td>
                <td class="py-1.5 text-right text-gray-600 dark:text-gray-400">
                  {{ formatTokens(group.total_tokens) }}
                </td>
                <td class="py-1.5 text-right text-green-600 dark:text-green-400">
                  ${{ formatCost(group.actual_cost) }}
                </td>
                <td v-if="showAccountCost" class="py-1.5 text-right text-orange-500 dark:text-orange-400">
                  ${{ formatCost(group.account_cost) }}
                </td>
                <td class="py-1.5 text-right text-sky-600 dark:text-sky-400">
                  {{ group.upstream_cost != null ? `$${formatCost(group.upstream_cost)}` : '—' }}
                </td>
                <td class="py-1.5 text-right text-gray-400 dark:text-gray-500">
                  ${{ formatCost(group.cost) }}
                </td>
              </tr>
              <!-- 上游账号 sub-rows -->
              <tr v-if="expandedKey === group.group_id">
                <td :colspan="colspan" class="p-0">
                  <table class="w-full bg-gray-50/50 text-xs dark:bg-dark-700/30">
                    <tbody>
                      <tr
                        v-for="account in group.accounts"
                        :key="`${group.group_id}-${account.account_id}`"
                        class="border-t border-gray-100/50 dark:border-dark-700/50"
                      >
                        <td class="max-w-[120px] truncate py-1 pl-6 text-gray-600 dark:text-gray-300" :title="account.account_name">
                          {{ account.account_name || `#${account.account_id}` }}
                        </td>
                        <td class="py-1 text-right text-gray-500 dark:text-gray-400">
                          {{ formatNumber(account.requests) }}
                        </td>
                        <td class="py-1 text-right text-gray-500 dark:text-gray-400">
                          {{ formatTokens(account.total_tokens) }}
                        </td>
                        <td class="py-1 text-right text-green-600 dark:text-green-400">
                          ${{ formatCost(account.actual_cost) }}
                        </td>
                        <td v-if="showAccountCost" class="py-1 text-right text-orange-500 dark:text-orange-400">
                          ${{ formatCost(account.account_cost) }}
                        </td>
                        <td class="py-1 text-right text-sky-600 dark:text-sky-400">
                          {{ upstreamCostFor(account) != null ? `$${formatCost(upstreamCostFor(account) as number)}` : '—' }}
                        </td>
                        <td class="py-1 pr-1 text-right text-gray-400 dark:text-gray-500">
                          ${{ formatCost(account.cost) }}
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>
    <div
      v-else
      class="flex h-48 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
    >
      {{ t('admin.dashboard.noDataAvailable') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Chart as ChartJS, ArcElement, Tooltip, Legend } from 'chart.js'
import { Doughnut } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import type { AccountGroupStat } from '@/types'

ChartJS.register(ArcElement, Tooltip, Legend)

const { t } = useI18n()

type DistributionMetric = 'tokens' | 'actual_cost'

const props = withDefaults(defineProps<{
  groups: AccountGroupStat[]
  loading?: boolean
  metric?: DistributionMetric
  showMetricToggle?: boolean
  showAccountCost?: boolean
  title?: string
  /** 账号 ID → 上游声明倍率；用于「上游成本」列 */
  upstreamRates?: Record<number, number>
}>(), {
  loading: false,
  metric: 'tokens',
  showMetricToggle: true,
  showAccountCost: true,
  title: '',
})

const emit = defineEmits<{
  'update:metric': [value: DistributionMetric]
}>()

interface GroupAggregate {
  group_id: number
  group_name: string
  requests: number
  total_tokens: number
  actual_cost: number
  account_cost: number
  cost: number
  upstream_cost: number | null
  accounts: AccountGroupStat[]
}

const expandedKey = ref<number | null>(null)
const showAccountCost = computed(() => props.showAccountCost)
const colspan = computed(() => showAccountCost.value ? 7 : 6)

// 上游成本 = 标准计费 × 上游声明倍率；没有倍率时返回 null（显示 —）。
const upstreamCostFor = (row: AccountGroupStat): number | null => {
  const rate = props.upstreamRates?.[row.account_id]
  if (typeof rate !== 'number' || !Number.isFinite(rate) || rate <= 0) return null
  return toFiniteNumber(row.cost) * rate
}

const aggregatedGroups = computed<GroupAggregate[]>(() => {
  const map = new Map<number, GroupAggregate>()
  for (const row of props.groups || []) {
    let group = map.get(row.group_id)
    if (!group) {
      group = {
        group_id: row.group_id,
        group_name: row.group_name,
        requests: 0,
        total_tokens: 0,
        actual_cost: 0,
        account_cost: 0,
        cost: 0,
        upstream_cost: null,
        accounts: [],
      }
      map.set(row.group_id, group)
    }
    group.requests += row.requests
    group.total_tokens += row.total_tokens
    group.actual_cost += row.actual_cost
    group.account_cost += row.account_cost || 0
    group.cost += row.cost
    const upstream = upstreamCostFor(row)
    if (upstream != null) {
      group.upstream_cost = (group.upstream_cost ?? 0) + upstream
    }
    group.accounts.push(row)
  }
  return Array.from(map.values())
})

const metricValue = (row: { total_tokens: number; actual_cost: number }): number =>
  props.metric === 'actual_cost' ? toFiniteNumber(row.actual_cost) : toFiniteNumber(row.total_tokens)

const displayGroups = computed(() => {
  const groups = [...aggregatedGroups.value]
  for (const group of groups) {
    group.accounts.sort((a, b) => metricValue(b) - metricValue(a))
  }
  return groups.sort((a, b) => metricValue(b) - metricValue(a))
})

const toggleBreakdown = (groupId: number) => {
  expandedKey.value = expandedKey.value === groupId ? null : groupId
}

const chartColors = [
  '#3b82f6',
  '#10b981',
  '#f59e0b',
  '#ef4444',
  '#8b5cf6',
  '#ec4899',
  '#e2703a',
  '#f0b13f',
  '#7d8b3c',
  '#b8432f'
]

const chartData = computed(() => {
  if (!displayGroups.value.length) return null
  return {
    labels: displayGroups.value.map((g) => g.group_name || String(g.group_id)),
    datasets: [
      {
        data: displayGroups.value.map((g) => metricValue(g)),
        backgroundColor: chartColors.slice(0, displayGroups.value.length),
        borderWidth: 0
      }
    ]
  }
})

const doughnutOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  plugins: {
    legend: {
      display: false
    },
    tooltip: {
      callbacks: {
        label: (context: any) => {
          const value = context.raw as number
          const total = context.dataset.data.reduce((a: number, b: number) => a + b, 0)
          const percentage = total > 0 ? ((value / total) * 100).toFixed(1) : '0.0'
          const formattedValue = props.metric === 'actual_cost'
            ? `$${formatCost(value)}`
            : formatTokens(value)
          return `${context.label}: ${formattedValue} (${percentage}%)`
        }
      }
    }
  }
}))

const formatTokens = (value: number): string => {
  const safe = toFiniteNumber(value)
  if (safe >= 1_000_000_000) return `${(safe / 1_000_000_000).toFixed(2)}B`
  if (safe >= 1_000_000) return `${(safe / 1_000_000).toFixed(2)}M`
  if (safe >= 1_000) return `${(safe / 1_000).toFixed(2)}K`
  return safe.toLocaleString()
}

const formatNumber = (value: number): string => toFiniteNumber(value).toLocaleString()

function toFiniteNumber(value: unknown): number {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatCost = (value: number | null | undefined): string => {
  const safeValue = toFiniteNumber(value)
  if (safeValue >= 1000) return (safeValue / 1000).toFixed(2) + 'K'
  if (safeValue >= 1) return safeValue.toFixed(2)
  if (safeValue >= 0.01) return safeValue.toFixed(3)
  return safeValue.toFixed(4)
}
</script>
