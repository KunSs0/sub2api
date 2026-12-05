import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { CheckInReward, CheckInStatus } from '@/api/checkIn'
import { apiClient } from '@/api/client'
import messages from '@/i18n/checkIn'
import CheckInView from '../CheckInView.vue'

const { useCheckInStore } = vi.hoisted(() => ({ useCheckInStore: vi.fn() }))
vi.mock('@/stores/checkIn', () => ({ useCheckInStore }))
vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn() } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('@/components/common/Pagination.vue', () => ({ default: { render: () => null } }))
vi.mock('vue-router', () => ({ RouterLink: { template: '<a><slot /></a>' } }))

enableAutoUnmount(afterEach)
afterEach(() => vi.resetAllMocks())

const eligible: CheckInStatus = {
  available: true, can_sign: true, signed_today: false, signed_count: 1, signed_dates: ['2026-05-11'],
  date: '2026-05-13', week_start: '2026-05-11', next_reset_at: '2026-05-18T00:00:00Z',
  fixed_enabled: true, incentive_enabled: true, weekly_reward_cents: 500, today_fixed_cents: 77,
  today_spend_cents: 23_456, estimated_incentive_cents: 1_173, threshold_cents: 10_000, rebate_bps: 500,
  credit_available_cents: 1_234,
}

const paid = {
  user_id: 42, date: '2026-05-11', status: 'paid' as const, config_version: 3,
  paid_at: '2026-05-11T12:00:00Z', expires_at: '2026-05-18T12:00:00Z',
}
const items: CheckInReward[] = [
  { ...paid, kind: 'incentive', spend_date: '2026-05-10', spend_cents: 12_000, amount_cents: 600 },
  { ...paid, kind: 'fixed', spend_cents: 0, amount_cents: 77 },
  { ...paid, date: '2026-05-04', kind: 'incentive', spend_date: '2026-05-04', spend_cents: 15_000, amount_cents: 750, status: 'retry', paid_at: '0001-01-01T00:00:00Z', expires_at: null },
]

function render(status: CheckInStatus) {
  const activity = reactive({
    accountId: 42, status: { ...status }, loading: false, failed: false, signing: false, showDot: status.can_sign, rewardRevision: 0,
    openDetail: () => () => undefined,
    sign: vi.fn(async () => {
      activity.status = { ...activity.status, signed_today: true, signed_count: 2, can_sign: false, today_incentive_status: 'pending' }
      activity.showDot = false
      activity.rewardRevision++
      return true
    }),
  })
  useCheckInStore.mockReturnValue(activity)
  return { activity, wrapper: mount(CheckInView, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages: {
        en: { checkIn: messages.en, common: { loading: 'Loading', refresh: 'Refresh' } },
      } })],
    },
  }) }
}

describe('CheckInView', () => {
  it('keeps check-in and reward history without per-reward cards or forecasts', async () => {
    const get = vi.mocked(apiClient.get).mockResolvedValue({ data: { items, total: items.length, page: 1, page_size: 20 } })
    const { activity, wrapper } = render(eligible)
    await flushPromises()

    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['This week: 1/7 check-ins', 'Reward history'])
    const [overview, history] = wrapper.findAll('section')
    expect(overview.text()).toContain('Account balance: $12.34')
    expect(overview.text()).toContain(messages.en.settlementHint)
    expect(overview.findAll('ol li')).toHaveLength(7)
    expect(overview.get('[aria-current="date"]').text()).toContain('Today')

    const sign = overview.get('button')
    expect(sign.text()).toBe('Check in now')
    expect(sign.element.disabled).toBe(false)
    await sign.trigger('click')
    await flushPromises()
    expect(activity.sign).toHaveBeenCalledOnce()
    expect(sign.text()).toBe('Checked in today')
    expect(sign.element.disabled).toBe(true)
    expect(overview.get('h2').text()).toBe('This week: 2/7 check-ins')
    expect(overview.get('[aria-current="date"]').text()).toContain('Checked in')
    expect(wrapper.findAll('h2')).toHaveLength(2)
    expect(overview.text()).not.toMatch(/Eligible spending today|Estimated rebate|Automatically paid the next platform day|\$234\.56|\$11\.73/)

    expect(get).toHaveBeenCalledTimes(2)
    expect(get).toHaveBeenLastCalledWith('/activities/check-in/rewards', { params: { page: 1, page_size: 20 } })
    expect(history.findAll('thead th').slice(0, 2).map(header => header.text())).toEqual(['Check-in date', 'Spending date'])
    const rows = history.findAll('tbody tr').map(row => row.findAll('td').map(cell => cell.text()))
    expect(rows[0].slice(0, 6)).toEqual(['2026-05-11', '2026-05-10', 'Spending reward', 'Paid', '$120.00', '$6.00'])
    expect(rows[1].slice(0, 6)).toEqual(['2026-05-11', '—', 'Fixed reward', 'Paid', '—', '$0.77'])
    expect(rows[2]).toEqual(['2026-05-04', '2026-05-04', 'Spending reward', 'Awaiting retry', '$150.00', '$7.50', '—', '—'])
  })

  it('shows today’s progress and enables signing only after the server confirms the minimum', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({ data: { items: [], total: 0, page: 1, page_size: 20 } })
    const { activity, wrapper } = render({
      ...eligible, can_sign: false, reason: 'insufficient_spend', today_spend_cents: 249, min_daily_spend_cents: 250,
    })
    await flushPromises()
    const overview = wrapper.findAll('section')[0]
    const sign = overview.get('button')
    expect(sign.element.disabled).toBe(true)
    expect(overview.get('[role="status"]').text()).toContain('$2.49 / $2.50')
    await sign.trigger('click')
    expect(activity.sign).not.toHaveBeenCalled()

    activity.status = { ...activity.status, can_sign: true, reason: undefined, today_spend_cents: 250 }
    activity.showDot = true
    await flushPromises()
    expect(overview.get('[role="status"]').text()).toContain('$2.50 / $2.50')
    expect(sign.element.disabled).toBe(false)
  })

  it('shows no settlement hint when spending rewards are disabled', async () => {
    vi.mocked(apiClient.get).mockResolvedValueOnce({ data: { items: [], total: 0, page: 1, page_size: 20 } })
    const { wrapper } = render({ ...eligible, incentive_enabled: false })
    await flushPromises()
    expect(wrapper.text()).not.toContain(messages.en.settlementHint)
    expect(wrapper.text()).toContain('Check in now')
    expect(wrapper.text()).toContain('Reward history')
  })
})
