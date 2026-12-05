import { computed, onScopeDispose, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { checkInApi, type CheckInStatus } from '@/api/checkIn'
import { canCheckInToday } from '@/utils/checkIn'
import { useAppStore } from './app'
import { useAuthStore } from './auth'

type Source = 'list' | 'detail'
const detailRefreshInterval = 60_000
const retryInterval = 300_000

export const useCheckInStore = defineStore('checkIn', () => {
  const auth = useAuthStore()
  const app = useAppStore()
  const accountId = computed(() => auth.isAuthenticated && !auth.isSimpleMode && (auth.isAdmin || !app.backendModeEnabled) ? auth.user?.id : undefined)
  const status = ref<CheckInStatus | null>(null)
  const loading = ref(false)
  const failed = ref(false)
  const signing = ref(false)
  const rewardRevision = ref(0)
  const showDot = computed(() => canCheckInToday(status.value))
  let sequence = 0
  let session = 0
  let detailViews = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let requested: { source: Source; promise: Promise<void> } | undefined
  let refreshAfterSign = false

  function schedule() {
    clearTimeout(timer)
    if (accountId.value == null || document.hidden) return
    const nextDay = Date.parse(status.value?.next_day_at ?? '')
    const remaining = nextDay - Date.now()
    const boundaryDelay = remaining > 0 ? remaining + 250 : retryInterval
    // Refresh available activity credit while the detail page is open. Sidebar
    // status follows the platform day and refreshes on focus.
    const delay = detailViews > 0 && status.value?.available
      ? Math.min(boundaryDelay, detailRefreshInterval)
      : failed.value ? Math.min(boundaryDelay, retryInterval) : boundaryDelay
    timer = setTimeout(() => void refresh(), delay)
  }

  function refresh(source: Source = detailViews > 0 ? 'detail' : 'list'): Promise<void> {
    if (accountId.value == null || signing.value) return Promise.resolve()
    if (requested && (requested.source === source || source === 'list')) return requested.promise
    const request = ++sequence
    loading.value = true
    failed.value = false
    const promise = (source === 'detail' ? checkInApi.status() : checkInApi.list())
      .then(result => { if (request === sequence) status.value = result })
      .catch(() => { if (request === sequence) failed.value = true })
      .finally(() => {
        if (request !== sequence) return
        requested = undefined
        loading.value = false
        schedule()
      })
    requested = { source, promise }
    return promise
  }

  function refreshAfterConfigSave() {
    if (signing.value) {
      refreshAfterSign = true
      return
    }
    // Start a fresh read so any pre-save response is ignored by the sequence guard.
    requested = undefined
    void refresh()
  }

  async function sign() {
    if (accountId.value == null || signing.value || !showDot.value) return false
    const attempt = session
    ++sequence // Discard a read begun before the mutation.
    requested = undefined
    loading.value = false
    signing.value = true
    try {
      const result = await checkInApi.sign()
      if (attempt !== session) return false
      // A config save during the sign request requires a fresh status from the server.
      if (!refreshAfterSign) status.value = result
      failed.value = false
      if (result.signed_today) ++rewardRevision.value
      return result.signed_today
    } catch (error) {
      // A changed spending requirement can make the previous eligibility stale.
      if (attempt === session && (error as { reason?: string } | null)?.reason === 'CHECK_IN_INSUFFICIENT_SPEND') {
        refreshAfterSign = true
      }
      return false
    } finally {
      if (attempt === session) {
        signing.value = false
        if (refreshAfterSign) {
          refreshAfterSign = false
          void refresh()
        } else {
          schedule()
        }
      }
    }
  }

  function openDetail() {
    ++detailViews
    void refresh('detail')
    return () => {
      --detailViews
      schedule()
    }
  }

  function onVisibilityOrFocus() {
    if (!document.hidden) void refresh()
    else clearTimeout(timer)
  }

  watch(accountId, () => {
    ++session
    ++sequence
    requested = undefined
    refreshAfterSign = false
    status.value = null
    loading.value = false
    failed.value = false
    signing.value = false
    clearTimeout(timer)
    void refresh()
  }, { immediate: true, flush: 'sync' })

  if (typeof window !== 'undefined') {
    window.addEventListener('focus', onVisibilityOrFocus)
    document.addEventListener('visibilitychange', onVisibilityOrFocus)
    onScopeDispose(() => {
      clearTimeout(timer)
      window.removeEventListener('focus', onVisibilityOrFocus)
      document.removeEventListener('visibilitychange', onVisibilityOrFocus)
    })
  }

  return { accountId, status, loading, failed, signing, showDot, rewardRevision, refresh, refreshAfterConfigSave, sign, openDetail }
})
