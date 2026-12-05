import { setActivePinia, createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { checkInApi, type CheckInStatus } from '@/api/checkIn'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useCheckInStore } from '@/stores/checkIn'

vi.mock('@/api/checkIn', () => ({ checkInApi: { list: vi.fn(), status: vi.fn(), sign: vi.fn() } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: vi.fn() }))
vi.mock('@/stores/app', () => ({ useAppStore: vi.fn() }))

function makeStatus(overrides: Partial<CheckInStatus> = {}): CheckInStatus {
  return {
    available: true, can_sign: true, signed_today: false, date: '2026-08-19', week_start: '2026-08-17',
    next_day_at: '2026-08-20T00:00:00Z', next_reset_at: '2026-08-24T00:00:00Z', signed_count: 0, signed_dates: [],
    today_spend_cents: 10_001, today_fixed_cents: 0, estimated_incentive_cents: 0, fixed_enabled: true,
    incentive_enabled: true, weekly_reward_cents: 500, threshold_cents: 10_000, rebate_bps: 500,
    credit_available_cents: 0, reason: '', ...overrides,
  }
}

const signed = makeStatus({ can_sign: false, signed_today: true, signed_count: 1, signed_dates: ['2026-08-19'] })
let auth: { isAuthenticated: boolean; isAdmin: boolean; isSimpleMode: boolean; user: { id: number } }
let app: { backendModeEnabled: boolean }
let store: ReturnType<typeof useCheckInStore> | undefined

beforeEach(() => {
  vi.resetAllMocks()
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-08-19T23:59:55Z'))
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  auth = reactive({ isAuthenticated: true, isAdmin: false, isSimpleMode: false, user: { id: 1 } })
  app = reactive({ backendModeEnabled: false })
  vi.mocked(useAuthStore).mockReturnValue(auth as ReturnType<typeof useAuthStore>)
  vi.mocked(useAppStore).mockReturnValue(app as ReturnType<typeof useAppStore>)
  vi.mocked(checkInApi.list).mockResolvedValue(makeStatus())
  vi.mocked(checkInApi.status).mockResolvedValue(makeStatus())
  setActivePinia(createPinia())
})

afterEach(() => {
  store?.$dispose()
  store = undefined
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('check-in server state', () => {
  it('keeps the dot after reading and after a failed sign; clears it on server confirmation', async () => {
    const s = store = useCheckInStore()
    await s.refresh()
    expect(s.showDot).toBe(true)
    const closeDetail = s.openDetail()
    await s.refresh('detail')
    expect(s.showDot).toBe(true)
    vi.mocked(checkInApi.sign).mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce(signed)
    expect(await s.sign()).toBe(false)
    expect(s.showDot).toBe(true)
    expect(await s.sign()).toBe(true)
    expect(s.showDot).toBe(false)
    expect(s.rewardRevision).toBe(1)
    closeDetail()
  })

  it('refreshes eligibility when a stale sign attempt is rejected for insufficient spending', async () => {
    const s = store = useCheckInStore()
    await s.refresh()
    expect(s.showDot).toBe(true)
    vi.mocked(checkInApi.sign).mockRejectedValueOnce({ reason: 'CHECK_IN_INSUFFICIENT_SPEND' })
    let resolveFresh!: (value: CheckInStatus) => void
    vi.mocked(checkInApi.list).mockReturnValueOnce(new Promise(resolve => { resolveFresh = resolve }))

    expect(await s.sign()).toBe(false)
    expect(checkInApi.list).toHaveBeenCalledTimes(2)
    const fresh = s.refresh()
    resolveFresh(makeStatus({ can_sign: false, reason: 'insufficient_spend' }))
    await fresh
    expect(s.showDot).toBe(false)
    expect(s.rewardRevision).toBe(0)
  })

  it('refreshes on visibility/focus and the next platform day', async () => {
    const s = store = useCheckInStore()
    await s.refresh()
    vi.mocked(checkInApi.list).mockResolvedValueOnce(signed)
    window.dispatchEvent(new Event('focus'))
    await s.refresh()
    expect(s.showDot).toBe(false)
    vi.mocked(checkInApi.list).mockResolvedValueOnce(makeStatus({ date: '2026-08-20', next_day_at: '2026-08-21T00:00:00Z' }))
    await vi.advanceTimersByTimeAsync(5250)
    expect(s.showDot).toBe(true)
    vi.mocked(checkInApi.list).mockResolvedValueOnce(makeStatus({ available: false, can_sign: false, reason: 'ended' }))
    document.dispatchEvent(new Event('visibilitychange'))
    await s.refresh()
    expect(s.showDot).toBe(false)
  })

  it('polls live spend only while the activity detail is open', async () => {
    vi.setSystemTime(new Date('2026-08-19T12:00:00Z'))
    const s = store = useCheckInStore()
    await s.refresh('list')
    await vi.advanceTimersByTimeAsync(300_000)
    expect(checkInApi.list).toHaveBeenCalledTimes(1)

    const closeDetail = s.openDetail()
    await s.refresh('detail')
    await vi.advanceTimersByTimeAsync(60_000)
    expect(checkInApi.status).toHaveBeenCalledTimes(2)
    closeDetail()
    await vi.advanceTimersByTimeAsync(300_000)
    expect(checkInApi.list).toHaveBeenCalledTimes(1)
    expect(checkInApi.status).toHaveBeenCalledTimes(2)
  })

  it('blocks anonymous, simple-mode, and non-admin backend-mode requests and drops stale account status', async () => {
    auth.isAuthenticated = false
    const s = store = useCheckInStore()
    expect(checkInApi.list).not.toHaveBeenCalled()
    auth.isSimpleMode = true
    auth.isAuthenticated = true
    expect(checkInApi.list).not.toHaveBeenCalled()
    app.backendModeEnabled = true
    auth.isSimpleMode = false
    expect(checkInApi.list).not.toHaveBeenCalled()
    let resolveOld!: (value: CheckInStatus) => void
    vi.mocked(checkInApi.list).mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
    app.backendModeEnabled = false
    vi.mocked(checkInApi.list).mockResolvedValueOnce(makeStatus({ can_sign: false, reason: 'ineligible' }))
    auth.user = { id: 2 }
    expect(s.status).toBeNull()
    await s.refresh()
    resolveOld(makeStatus())
    await Promise.resolve()
    expect(s.status?.available).toBe(true)
    expect(s.showDot).toBe(false)
    expect(checkInApi.list).toHaveBeenCalledTimes(2)
  })

  it.each([false, true])('allows a full-mode admin to check in (backend mode=%s)', async (backendModeEnabled) => {
    auth.isAdmin = true
    app.backendModeEnabled = backendModeEnabled
    const s = store = useCheckInStore()
    await s.refresh()
    expect(s.accountId).toBe(1)
    expect(s.showDot).toBe(true)
    expect(checkInApi.list).toHaveBeenCalledTimes(1)

    auth.isSimpleMode = true
    await s.refresh()
    expect(s.accountId).toBeUndefined()
    expect(s.status).toBeNull()
    expect(s.showDot).toBe(false)
    expect(checkInApi.list).toHaveBeenCalledTimes(1)
  })

  it.each(['list', 'detail'] as const)('refreshes %s after a config save without reusing or applying a stale response', async (source) => {
    auth.isAdmin = true
    const read = vi.mocked(source === 'list' ? checkInApi.list : checkInApi.status)
    let resolveOld!: (value: CheckInStatus) => void
    read.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
    const s = store = useCheckInStore()
    const closeDetail = source === 'detail' ? s.openDetail() : undefined
    const stale = s.refresh(source)
    const paused = makeStatus({ available: false, can_sign: false, reason: 'disabled' })
    read.mockResolvedValueOnce(paused)

    s.refreshAfterConfigSave()
    expect(read).toHaveBeenCalledTimes(2)
    await s.refresh(source)
    expect(s.status).toEqual(paused)

    resolveOld(makeStatus())
    await stale
    expect(s.status).toEqual(paused)
    expect(s.showDot).toBe(false)
    closeDetail?.()
  })

  it('reloads after an overlapping sign instead of applying its pre-save status', async () => {
    auth.isAdmin = true
    const s = store = useCheckInStore()
    await s.refresh()
    let resolveSign!: (value: CheckInStatus) => void
    let resolveFresh!: (value: CheckInStatus) => void
    vi.mocked(checkInApi.sign).mockReturnValueOnce(new Promise(resolve => { resolveSign = resolve }))
    vi.mocked(checkInApi.list).mockReturnValueOnce(new Promise(resolve => { resolveFresh = resolve }))
    const signing = s.sign()
    s.refreshAfterConfigSave()
    expect(checkInApi.list).toHaveBeenCalledTimes(1)

    resolveSign(signed)
    expect(await signing).toBe(true)
    expect(s.rewardRevision).toBe(1)
    expect(s.status?.signed_today).toBe(false)
    expect(checkInApi.list).toHaveBeenCalledTimes(2)

    const updated = { ...signed, weekly_reward_cents: 520 }
    resolveFresh(updated)
    await s.refresh()
    expect(s.status).toEqual(updated)
    expect(s.showDot).toBe(false)
  })
})
