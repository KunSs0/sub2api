<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- Header -->
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">
            {{ t('admin.subServices.title') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ t('checkIn.adminDescription') }}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <RouterLink to="/admin/sub-services/balance-grants" class="btn btn-secondary">{{ t('checkIn.balanceGrants.title') }}</RouterLink>
          <button class="btn btn-secondary" :disabled="loading" @click="load">
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <div v-if="error" class="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900 dark:bg-red-950 dark:text-red-300">
        {{ error }}
      </div>

      <div class="card overflow-x-auto">
        <table class="w-full whitespace-nowrap text-left text-sm">
          <thead class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-gray-400">
            <tr><th v-for="column in ['service', 'type', 'status', 'actions']" :key="column" scope="col" class="px-4 py-3">{{ t(`checkIn.${column}`) }}</th></tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="item in services" :key="item.id">
              <th scope="row" class="px-4 py-3 font-semibold">{{ item.type === 'activity' ? t('checkIn.title') : item.display_name }} <span class="ml-1 font-mono text-xs font-normal text-gray-500 dark:text-gray-400">{{ item.id }}</span></th>
              <td class="px-4 py-3">{{ t(item.type === 'activity' ? 'checkIn.activityService' : (item.type === 'pool' ? 'claudePool.admin.serviceType' : 'checkIn.keyService')) }}</td>
              <td class="px-4 py-3"><span class="rounded px-2 py-0.5 text-xs" :class="item.enabled ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'">{{ t(item.enabled ? 'common.enabled' : 'common.disabled') }}</span></td>
              <td class="px-4 py-3">
                <div v-if="item.type === 'activity'" class="flex gap-2">
                  <RouterLink v-for="tab in ['config', 'simulate', 'rewards']" :key="tab" :to="{ path: '/admin/sub-services/check-in', query: tab === 'config' ? {} : { tab } }" class="btn btn-secondary btn-sm">{{ t(`checkIn.${tab}`) }}</RouterLink>
                </div>
                <div v-else-if="item.type === 'pool'" class="flex gap-2">
                  <button class="btn btn-secondary btn-sm" :aria-expanded="poolOpen" @click="openPoolConfig">{{ t('claudePool.admin.config') }}</button>
                </div>
                <div v-else class="flex gap-2">
                  <button class="btn btn-secondary btn-sm" :aria-expanded="configId === item.id" @click="configId = configId === item.id ? '' : item.id">{{ t('checkIn.config') }}</button>
                  <button class="btn btn-secondary btn-sm" :aria-expanded="selected?.id === item.id" @click="toggleKeys(item)">{{ selected?.id === item.id ? t('admin.subServices.hideKeys') : t('admin.subServices.viewKeys') }}</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-for="item in configuredServices" :key="item.id" class="card p-6">
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ item.display_name }}</h2>
        <p v-if="item.description" class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ item.description }}</p>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.subServices.keyName') }}: <span class="font-mono">{{ item.key_name }}</span></p>

        <div class="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-3">
          <div class="lg:col-span-2">
            <label class="input-label">{{ t('admin.subServices.group') }}</label>
            <select v-model="drafts[item.id].group_id" class="input">
              <option :value="null">{{ t('admin.subServices.groupPlaceholder') }}</option>
              <option v-for="group in groups" :key="group.id" :value="group.id">
                {{ group.name }} (#{{ group.id }})
              </option>
            </select>
            <p class="input-hint">{{ t('admin.subServices.groupHint') }}</p>
          </div>
          <div class="flex items-end justify-between gap-3">
            <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
              <input v-model="drafts[item.id].enabled" type="checkbox" class="h-4 w-4" />
              {{ t('admin.subServices.enabled') }}
            </label>
            <button
              class="btn btn-primary"
              :disabled="savingId === item.id || !dirty(item)"
              @click="save(item)"
            >
              {{ t('common.save') }}
            </button>
          </div>
        </div>

        <div v-if="!item.group_id" class="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-300">
          {{ t('admin.subServices.noGroup') }}
        </div>
      </div>

      <!-- Claude 号池配置 -->
      <div v-if="poolService && poolOpen" class="card p-6">
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('claudePool.admin.config') }}</h2>
        <p v-if="poolService.description" class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ poolService.description }}</p>

        <div
          v-if="poolConfigError"
          class="mt-4 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700 dark:border-red-900 dark:bg-red-950 dark:text-red-300"
        >
          {{ poolConfigError }}
        </div>

        <div class="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-2">
          <div>
            <label class="input-label">{{ t('claudePool.admin.upstream') }}</label>
            <input v-model="poolForm.upstream" class="input" :placeholder="t('claudePool.admin.upstreamPlaceholder')" />
            <p class="input-hint">{{ t('claudePool.admin.upstreamHint') }}</p>
          </div>
          <div>
            <label class="input-label">{{ t('claudePool.admin.email') }}</label>
            <input v-model="poolForm.email" class="input" autocomplete="off" />
          </div>
          <div>
            <label class="input-label">{{ t('claudePool.admin.password') }}</label>
            <input
              v-model="poolForm.password"
              type="password"
              class="input"
              autocomplete="new-password"
              :placeholder="t('claudePool.admin.passwordPlaceholder')"
            />
            <p class="input-hint">{{ poolConfig?.has_password ? t('claudePool.admin.passwordSet') : t('claudePool.admin.passwordUnset') }}</p>
          </div>
          <div>
            <label class="input-label">{{ t('claudePool.admin.accessToken') }}</label>
            <input
              v-model="poolForm.access_token"
              type="password"
              class="input"
              autocomplete="new-password"
              :placeholder="t('claudePool.admin.tokenPlaceholder')"
            />
            <p class="input-hint">
              {{ poolConfig?.has_access_token ? t('claudePool.admin.accessTokenSet') : t('claudePool.admin.accessTokenUnset') }}
            </p>
          </div>
          <div>
            <label class="input-label">{{ t('claudePool.admin.refreshToken') }}</label>
            <input
              v-model="poolForm.refresh_token"
              type="password"
              class="input"
              autocomplete="new-password"
              :placeholder="t('claudePool.admin.tokenPlaceholder')"
            />
            <p class="input-hint">
              {{ poolConfig?.has_refresh_token ? t('claudePool.admin.refreshTokenSet') : t('claudePool.admin.refreshTokenUnset') }}
            </p>
          </div>
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="input-label">{{ t('claudePool.admin.cacheTtl') }}</label>
              <input v-model.number="poolForm.cache_ttl_seconds" type="number" min="5" max="3600" class="input" />
            </div>
            <div>
              <label class="input-label">{{ t('claudePool.admin.pollSeconds') }}</label>
              <input v-model.number="poolForm.poll_seconds" type="number" min="15" max="3600" class="input" />
            </div>
          </div>
        </div>

        <div class="mt-4">
          <label class="input-label">{{ t('claudePool.admin.allowedUsers') }}</label>
          <OpenAIFastPolicyUserSelector v-model="poolForm.allowed_user_ids" />
          <p class="input-hint">{{ t('claudePool.admin.allowedUsersHint') }}</p>
        </div>

        <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
          <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="poolForm.enabled" type="checkbox" class="h-4 w-4" />
            {{ t('claudePool.admin.enabled') }}
          </label>
          <div class="flex items-center gap-2">
            <button
              v-if="poolConfig?.has_access_token || poolConfig?.has_refresh_token"
              class="btn btn-secondary"
              :disabled="poolSaving"
              @click="clearPoolTokens"
            >
              {{ t('claudePool.admin.clearTokens') }}
            </button>
            <button class="btn btn-primary" :disabled="poolSaving" @click="savePoolConfig">
              {{ poolSaving ? t('claudePool.admin.saving') : t('claudePool.admin.save') }}
            </button>
          </div>
        </div>
      </div>

      <!-- Keys panel -->
      <div v-if="selected" class="card p-6">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('admin.subServices.keysTitle', { id: selected.id }) }}
          </h2>
          <div class="flex items-center gap-2">
            <select v-model="keysStatus" class="input w-40" @change="loadKeys(1)">
              <option value="">{{ t('admin.subServices.allStatus') }}</option>
              <option value="active">{{ t('common.enabled') }}</option>
              <option value="disabled">{{ t('common.disabled') }}</option>
            </select>
            <button class="btn btn-secondary" :disabled="keysLoading" @click="loadKeys(keysPage)">
              {{ t('common.refresh') }}
            </button>
          </div>
        </div>

        <div class="mt-4 overflow-x-auto">
          <table class="min-w-full divide-y divide-gray-100 text-sm dark:divide-dark-700">
            <thead class="bg-gray-50 text-left text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
                <th class="px-4 py-3">ID</th>
                <th class="px-4 py-3">{{ t('admin.subServices.user') }}</th>
                <th class="px-4 py-3">{{ t('admin.subServices.key') }}</th>
                <th class="px-4 py-3">{{ t('admin.subServices.group') }}</th>
                <th class="px-4 py-3">{{ t('admin.subServices.status') }}</th>
                <th class="px-4 py-3">{{ t('admin.subServices.createdAt') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="key in keys" :key="key.id">
                <td class="px-4 py-3">{{ key.id }}</td>
                <td class="px-4 py-3">{{ key.user_email || key.user_id }}</td>
                <td class="px-4 py-3 font-mono text-xs">{{ maskKey(key.key) }}</td>
                <td class="px-4 py-3">{{ key.group_name || '—' }}</td>
                <td class="px-4 py-3">{{ key.status }}</td>
                <td class="px-4 py-3">{{ formatTime(key.created_at) }}</td>
              </tr>
              <tr v-if="!keysLoading && keys.length === 0">
                <td colspan="6" class="px-4 py-8 text-center text-gray-500 dark:text-gray-400">
                  {{ t('admin.subServices.noKeys') }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
          <div class="text-sm text-gray-500 dark:text-gray-400">
            {{ t('admin.subServices.total', { total: keysTotal }) }}
          </div>
          <div class="flex items-center gap-2">
            <button class="btn btn-secondary btn-sm" :disabled="keysPage <= 1" @click="loadKeys(keysPage - 1)">
              {{ t('admin.subServices.prevPage') }}
            </button>
            <span class="text-sm">{{ keysPage }}</span>
            <button
              class="btn btn-secondary btn-sm"
              :disabled="keysPage * keysPageSize >= keysTotal"
              @click="loadKeys(keysPage + 1)"
            >
              {{ t('admin.subServices.nextPage') }}
            </button>
          </div>
        </div>

        <div class="mt-6 rounded-lg border border-gray-200 p-4 dark:border-dark-700">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
            {{ t('admin.subServices.migrateTitle') }}
          </h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.subServices.migrateHint') }}
          </p>
          <div class="mt-3 flex flex-wrap items-center gap-2">
            <select v-model="migrateGroupId" class="input w-64">
              <option :value="null">{{ t('admin.subServices.groupPlaceholder') }}</option>
              <option v-for="group in groups" :key="group.id" :value="group.id">
                {{ group.name }} (#{{ group.id }})
              </option>
            </select>
            <button class="btn btn-primary" :disabled="!migrateGroupId || migrating" @click="migrate">
              {{ t('admin.subServices.migrateAction') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { getAll as getAllGroups } from '@/api/admin/groups'
import OpenAIFastPolicyUserSelector from '@/views/admin/settings/OpenAIFastPolicyUserSelector.vue'
import {
  getClaudePoolConfig,
  listSubServiceKeys,
  listSubServices,
  migrateSubServiceKeys,
  updateClaudePoolConfig,
  updateSubService,
  type ClaudePoolAdminConfig,
  type KeySubService,
  type PoolSubService,
  type SubService,
  type SubServiceKeyItem,
} from '@/api/admin/subServices'

const { t } = useI18n()

interface Draft {
  group_id: number | null
  enabled: boolean
  savedGroupId: number | null
  savedEnabled: boolean
}

const services = ref<SubService[]>([])
const configId = ref('')
const configuredServices = computed(() => services.value.filter((item): item is KeySubService => item.type !== 'activity' && item.type !== 'pool' && item.id === configId.value))
const groups = ref<Array<{ id: number; name: string }>>([])
const drafts = reactive<Record<string, Draft>>({})
const loading = ref(false)
const error = ref('')
const savingId = ref('')

const poolService = computed(() => services.value.find((item): item is PoolSubService => item.type === 'pool'))
const poolOpen = ref(false)
const poolConfig = ref<ClaudePoolAdminConfig | null>(null)
const poolSaving = ref(false)
const poolConfigError = ref('')
const poolForm = reactive({
  enabled: true,
  upstream: '',
  email: '',
  password: '',
  access_token: '',
  refresh_token: '',
  cache_ttl_seconds: 30,
  poll_seconds: 60,
  allowed_user_ids: [] as number[],
})

const selected = ref<KeySubService | null>(null)
const keys = ref<SubServiceKeyItem[]>([])
const keysTotal = ref(0)
const keysPage = ref(1)
const keysPageSize = 20
const keysStatus = ref('')
const keysLoading = ref(false)
const migrating = ref(false)
const migrateGroupId = ref<number | null>(null)

function maskKey(key: string): string {
  if (!key) return '—'
  if (key.length <= 12) return `${key.slice(0, 4)}***`
  return `${key.slice(0, 8)}***${key.slice(-4)}`
}

function formatTime(value: string): string {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function syncDraft(item: KeySubService) {
  drafts[item.id] = {
    group_id: item.group_id,
    enabled: item.enabled,
    savedGroupId: item.group_id,
    savedEnabled: item.enabled,
  }
}

function dirty(item: KeySubService): boolean {
  const draft = drafts[item.id]
  if (!draft) return false
  return draft.group_id !== draft.savedGroupId || draft.enabled !== draft.savedEnabled
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [serviceList, groupList] = await Promise.all([
      listSubServices(),
      getAllGroups().catch(() => []),
    ])
    for (const item of serviceList) {
      if (item.type !== 'activity' && item.type !== 'pool') syncDraft(item)
    }
    services.value = serviceList
    groups.value = (groupList || []).map((group) => ({ id: group.id, name: group.name }))
  } catch (err: any) {
    error.value = err?.message || String(err)
  } finally {
    loading.value = false
  }
}

async function save(item: KeySubService) {
  const draft = drafts[item.id]
  if (!draft) return
  savingId.value = item.id
  error.value = ''
  try {
    const saved = await updateSubService(item.id, {
      group_id: draft.group_id ?? 0,
      enabled: draft.enabled,
    })
    const index = services.value.findIndex((service) => service.id === item.id)
    if (index >= 0) {
      services.value[index] = saved
      syncDraft(saved)
    }
    if (selected.value?.id === item.id) {
      selected.value = saved
    }
  } catch (err: any) {
    error.value = err?.message || String(err)
  } finally {
    savingId.value = ''
  }
}

function applyPoolConfig(config: ClaudePoolAdminConfig) {
  poolConfig.value = config
  poolForm.enabled = config.enabled
  poolForm.upstream = config.upstream || ''
  poolForm.email = config.email || ''
  poolForm.password = ''
  poolForm.access_token = ''
  poolForm.refresh_token = ''
  poolForm.cache_ttl_seconds = config.cache_ttl_seconds
  poolForm.poll_seconds = config.poll_seconds
  poolForm.allowed_user_ids = Array.isArray(config.allowed_user_ids) ? [...config.allowed_user_ids] : []
}

async function loadPoolConfig() {
  poolConfigError.value = ''
  try {
    applyPoolConfig(await getClaudePoolConfig())
  } catch (err: any) {
    poolConfigError.value = err?.message || String(err)
  }
}

async function openPoolConfig() {
  poolOpen.value = !poolOpen.value
  if (poolOpen.value) await loadPoolConfig()
}

async function clearPoolTokens() {
  poolSaving.value = true
  poolConfigError.value = ''
  try {
    applyPoolConfig(await updateClaudePoolConfig({ clear_tokens: true }))
  } catch (err: any) {
    poolConfigError.value = err?.message || String(err)
  } finally {
    poolSaving.value = false
  }
}

async function savePoolConfig() {
  poolSaving.value = true
  poolConfigError.value = ''
  try {
    const payload: Parameters<typeof updateClaudePoolConfig>[0] = {
      enabled: poolForm.enabled,
      upstream: poolForm.upstream.trim(),
      email: poolForm.email.trim(),
      cache_ttl_seconds: Number(poolForm.cache_ttl_seconds) || 30,
      poll_seconds: Number(poolForm.poll_seconds) || 60,
      allowed_user_ids: [...poolForm.allowed_user_ids],
    }
    if (poolForm.password.trim()) payload.password = poolForm.password
    if (poolForm.access_token.trim()) payload.access_token = poolForm.access_token.trim()
    if (poolForm.refresh_token.trim()) payload.refresh_token = poolForm.refresh_token.trim()
    applyPoolConfig(await updateClaudePoolConfig(payload))
    const index = services.value.findIndex((service) => service.type === 'pool')
    if (index >= 0 && services.value[index]) {
      services.value[index] = { ...services.value[index], enabled: poolForm.enabled }
    }
  } catch (err: any) {
    poolConfigError.value = err?.message || String(err)
  } finally {
    poolSaving.value = false
  }
}

async function toggleKeys(item: KeySubService) {
  if (selected.value?.id === item.id) {
    selected.value = null
    return
  }
  selected.value = item
  keysPage.value = 1
  keysStatus.value = ''
  migrateGroupId.value = item.group_id
  await loadKeys(1)
}

async function loadKeys(page: number) {
  if (!selected.value) return
  keysLoading.value = true
  error.value = ''
  try {
    const result = await listSubServiceKeys(selected.value.id, {
      page,
      page_size: keysPageSize,
      status: keysStatus.value || undefined,
    })
    keys.value = result.items || []
    keysTotal.value = result.total || 0
    keysPage.value = page
  } catch (err: any) {
    error.value = err?.message || String(err)
  } finally {
    keysLoading.value = false
  }
}

async function migrate() {
  if (!selected.value || !migrateGroupId.value) return
  if (!window.confirm(t('admin.subServices.migrateConfirm', { count: keysTotal.value }))) return
  migrating.value = true
  error.value = ''
  try {
    await migrateSubServiceKeys(selected.value.id, migrateGroupId.value)
    await loadKeys(keysPage.value)
  } catch (err: any) {
    error.value = err?.message || String(err)
  } finally {
    migrating.value = false
  }
}

onMounted(load)
</script>
