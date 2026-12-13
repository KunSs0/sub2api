<template>
  <AppLayout>
    <div class="space-y-5">
      <!-- Header -->
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">
            {{ t('claudePool.title') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ t('claudePool.subtitle') }}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <span
            class="inline-flex items-center gap-2 rounded-full border border-gray-200 bg-white/70 px-3 py-1 text-xs text-gray-500 shadow-card dark:border-dark-700 dark:bg-dark-800/60 dark:text-gray-400"
          >
            <span class="h-1.5 w-1.5 rounded-full" :class="liveDotClass" />
            {{ liveText }}
          </span>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="loading || forbidden"
            @click="load(true)"
          >
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
            {{ t('claudePool.refresh') }}
          </button>
        </div>
      </div>

      <!-- Forbidden -->
      <div v-if="forbidden" class="card p-8 text-center">
        <p class="text-base font-semibold text-gray-900 dark:text-white">
          {{ t('claudePool.forbiddenTitle') }}
        </p>
        <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">
          {{ t('claudePool.forbiddenDesc') }}
        </p>
      </div>

      <template v-else>
        <!-- Error banner -->
        <div
          v-if="error && hasData"
          class="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-200"
        >
          {{ t('claudePool.staleWarning') }}
        </div>

        <!-- Overview -->
        <section class="card p-5">
          <div class="flex flex-wrap items-end justify-between gap-2">
            <div class="flex flex-wrap items-baseline gap-3">
              <div class="text-3xl font-semibold tabular-nums text-gray-900 dark:text-white">
                {{ total ? rate : '--' }}<span class="ml-1 text-sm font-normal text-gray-500 dark:text-gray-400">{{
                  t('claudePool.rateSuffix')
                }}</span>
              </div>
            </div>
            <p class="text-sm tabular-nums text-gray-500 dark:text-gray-400">
              {{ t('claudePool.summary', { active: counts.active, total, paused: counts.paused, unavailable: counts.unavailable }) }}
            </p>
          </div>

          <div class="mt-4 flex h-2 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
            <div class="h-full bg-primary-600 transition-all duration-300" :style="{ width: `${ratio(counts.active)}%` }" />
            <div class="h-full bg-accent-500 transition-all duration-300" :style="{ width: `${ratio(counts.paused)}%` }" />
            <div class="h-full bg-gray-500 transition-all duration-300" :style="{ width: `${ratio(counts.unavailable)}%` }" />
          </div>

          <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
            <div class="flex flex-wrap gap-2">
              <button
                v-for="tab in tabs"
                :key="tab.key"
                type="button"
                class="inline-flex items-center gap-2 rounded-lg border px-3 py-1 text-xs font-medium transition-colors"
                :class="filter === tab.key
                  ? 'border-primary-300 bg-primary-50 text-primary-700 dark:border-primary-500/40 dark:bg-primary-500/10 dark:text-primary-300'
                  : 'border-transparent bg-gray-100 text-gray-500 hover:text-gray-900 dark:bg-dark-700 dark:text-gray-400 dark:hover:text-gray-100'"
                @click="filter = tab.key"
              >
                <span v-if="tab.dot" class="h-1.5 w-1.5 rounded-full" :class="tab.dot" />
                {{ tab.label }}
                <span class="rounded bg-black/5 px-1 tabular-nums dark:bg-white/10">{{ tab.count }}</span>
              </button>
            </div>
            <input
              v-model="query"
              type="search"
              autocomplete="off"
              class="input input-sm w-full sm:w-52"
              :placeholder="t('claudePool.searchPlaceholder')"
            />
          </div>
        </section>

        <!-- Skeleton -->
        <div
          v-if="loading && !hasData"
          class="grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4"
        >
          <div v-for="i in 6" :key="i" class="card space-y-3 p-4">
            <div class="h-4 w-1/2 animate-pulse rounded bg-gray-200 dark:bg-dark-700" />
            <div class="h-2 w-full animate-pulse rounded bg-gray-100 dark:bg-dark-700/60" />
            <div class="h-2 w-4/5 animate-pulse rounded bg-gray-100 dark:bg-dark-700/60" />
          </div>
        </div>

        <!-- Empty -->
        <div v-else-if="!list.length" class="card p-8 text-center">
          <p class="text-sm text-gray-500 dark:text-gray-400">
            {{ t('claudePool.emptyTitle') }}
          </p>
        </div>

        <!-- Cards -->
        <div v-else class="grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          <article
            v-for="item in list"
            :key="item.name"
            class="card flex flex-col gap-3 p-4"
            :class="{ 'opacity-85': statusOf(item) === 'unavailable' }"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <span class="h-2 w-2 shrink-0" :class="dotClass(statusOf(item))" />
                <span class="truncate text-sm font-semibold text-gray-900 dark:text-white">
                  {{ item.name || t('claudePool.unnamed') }}
                </span>
              </div>
              <span class="shrink-0 rounded border px-2 py-0.5 text-[11px] font-semibold" :class="badgeClass(statusOf(item))">
                {{ statusLabel(statusOf(item)) }}
              </span>
            </div>

            <div class="space-y-2">
              <div v-if="!item.usage_windows?.length" class="text-xs text-gray-400 dark:text-gray-500">
                {{ t('claudePool.noWindows') }}
              </div>
              <div v-for="win in item.usage_windows" :key="win.kind" class="space-y-1">
                <div class="flex items-center justify-between gap-2 text-xs">
                  <span class="text-gray-500 dark:text-gray-400">{{ windowLabel(win.kind) }}</span>
                  <span class="inline-flex items-baseline gap-2 font-semibold tabular-nums text-gray-700 dark:text-gray-200">
                    <span v-if="resetLabel(win.resets_at)" class="text-[11px] font-normal text-gray-400 dark:text-gray-500">
                      {{ resetLabel(win.resets_at) }}
                    </span>
                    {{ pct(win.utilization) }}%
                  </span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                  <div class="h-full rounded-full transition-all duration-300" :class="barClass(win.utilization)" :style="{ width: `${pct(win.utilization)}%` }" />
                </div>
              </div>
            </div>

            <div class="mt-auto flex items-center justify-between border-t border-gray-100 pt-2 text-[11px] text-gray-400 dark:border-dark-700 dark:text-gray-500">
              <span>{{ t('claudePool.updatedAt', { time: formatRelativeTime(item.observed_at) }) }}</span>
            </div>
          </article>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { fetchClaudePoolSnapshot, type ClaudePoolItem, type ClaudePoolSnapshot } from '@/api/claudePool'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import { formatRelativeTime } from '@/utils/format'

const { t } = useI18n()

const snapshot = ref<ClaudePoolSnapshot | null>(null)
const items = ref<ClaudePoolItem[]>([])
const loading = ref(false)
const error = ref('')
const forbidden = ref(false)
const filter = ref<'' | 'active' | 'paused' | 'unavailable'>('')
const query = ref('')

let timer: ReturnType<typeof setTimeout> | undefined

const STATUS = ['active', 'paused', 'unavailable'] as const
type PoolStatus = (typeof STATUS)[number]

const hasData = computed(() => items.value.length > 0 || snapshot.value !== null)
const total = computed(() => items.value.length)

function statusOf(item: ClaudePoolItem): PoolStatus {
  return STATUS.includes(item.status as PoolStatus) ? (item.status as PoolStatus) : 'unavailable'
}

const counts = computed(() => {
  const out = { active: 0, paused: 0, unavailable: 0 }
  items.value.forEach((item) => {
    out[statusOf(item)] += 1
  })
  return out
})

const rate = computed(() => (total.value ? Math.round((counts.value.active / total.value) * 100) : 0))

function ratio(value: number): number {
  return total.value ? (value / total.value) * 100 : 0
}

const tabs = computed(() => [
  { key: '' as const, label: t('claudePool.tabAll'), count: total.value, dot: '' },
  { key: 'active' as const, label: t('claudePool.status.active'), count: counts.value.active, dot: 'bg-primary-600' },
  { key: 'paused' as const, label: t('claudePool.status.paused'), count: counts.value.paused, dot: 'bg-accent-500' },
  { key: 'unavailable' as const, label: t('claudePool.status.unavailable'), count: counts.value.unavailable, dot: 'bg-gray-500' },
])

const list = computed(() => {
  const q = query.value.trim().toLowerCase()
  return items.value
    .filter((item) => {
      if (filter.value && statusOf(item) !== filter.value) return false
      if (q && !String(item.name || '').toLowerCase().includes(q)) return false
      return true
    })
    .sort((a, b) => STATUS.indexOf(statusOf(a)) - STATUS.indexOf(statusOf(b)))
})

const liveText = computed(() => {
  if (loading.value && !hasData.value) return t('claudePool.statusLoading')
  if (!hasData.value) return t('claudePool.statusDown')
  const meta = snapshot.value
  const time = formatRelativeTime(meta?.fetched_at || meta?.served_at)
  return meta?.stale ? t('claudePool.statusStale', { time }) : t('claudePool.statusSynced', { time })
})

const liveDotClass = computed(() => {
  if (!hasData.value) return 'bg-gray-400'
  return snapshot.value?.stale ? 'bg-accent-500' : 'bg-primary-500'
})

function statusLabel(status: PoolStatus): string {
  return t(`claudePool.status.${status}`)
}

function badgeClass(status: PoolStatus): string {
  switch (status) {
    case 'active':
      return 'border-primary-200 bg-primary-50 text-primary-700 dark:border-primary-500/40 dark:bg-primary-500/10 dark:text-primary-300'
    case 'paused':
      return 'border-accent-200 bg-accent-50 text-accent-700 dark:border-accent-500/40 dark:bg-accent-500/10 dark:text-accent-300'
    default:
      return 'border-gray-200 bg-gray-100 text-gray-600 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300'
  }
}

function dotClass(status: PoolStatus): string {
  switch (status) {
    case 'active':
      return 'bg-primary-600'
    case 'paused':
      return 'bg-accent-500'
    default:
      return 'bg-gray-500'
  }
}

function windowLabel(kind: string): string {
  const known = ['five_hour', 'seven_day', 'seven_day_fable', 'seven_day_opus', 'seven_day_sonnet']
  return known.includes(kind) ? t(`claudePool.window.${kind}`) : kind
}

function pct(value: number): number {
  const n = Number(value)
  if (!Number.isFinite(n)) return 0
  return Math.min(100, Math.max(0, Math.round(n)))
}

function barClass(value: number): string {
  const v = pct(value)
  if (v >= 85) return 'bg-primary-700'
  if (v >= 60) return 'bg-primary-400'
  return 'bg-accent-400'
}

function resetLabel(iso: string | undefined): string {
  if (!iso) return ''
  const diff = (new Date(iso).getTime() - Date.now()) / 1000
  if (!Number.isFinite(diff) || diff <= 0) return ''
  if (diff < 3600) return t('claudePool.resetMinutes', { count: Math.max(1, Math.ceil(diff / 60)) })
  if (diff < 86400) {
    const hours = Math.floor(diff / 3600)
    const minutes = Math.floor((diff % 3600) / 60)
    return minutes
      ? t('claudePool.resetHoursMinutes', { hours, minutes })
      : t('claudePool.resetHours', { hours })
  }
  const days = Math.floor(diff / 86400)
  const hours = Math.floor((diff % 86400) / 3600)
  return hours ? t('claudePool.resetDaysHours', { days, hours }) : t('claudePool.resetDays', { days })
}

function schedule(pollSeconds: number): void {
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => {
    if (document.visibilityState === 'hidden') {
      schedule(pollSeconds)
      return
    }
    load(false)
  }, Math.max(15, pollSeconds) * 1000)
}

async function load(force: boolean): Promise<void> {
  if (loading.value) return
  loading.value = true
  try {
    const data = await fetchClaudePoolSnapshot(force)
    forbidden.value = false
    snapshot.value = data
    items.value = Array.isArray(data.items) ? data.items : []
    error.value = ''
    schedule(data.poll_seconds || 60)
  } catch (err) {
    const code = extractApiErrorCode(err)
    if (code === 'CLAUDE_POOL_FORBIDDEN' || code === 'CLAUDE_POOL_DISABLED') {
      forbidden.value = true
      items.value = []
      snapshot.value = null
      return
    }
    error.value = extractApiErrorMessage(err)
    schedule(60)
  } finally {
    loading.value = false
  }
}

function onVisibilityChange(): void {
  if (document.visibilityState === 'visible' && !forbidden.value) {
    load(false)
  }
}

onMounted(() => {
  load(false)
  document.addEventListener('visibilitychange', onVisibilityChange)
})

onBeforeUnmount(() => {
  if (timer) clearTimeout(timer)
  document.removeEventListener('visibilitychange', onVisibilityChange)
})
</script>
