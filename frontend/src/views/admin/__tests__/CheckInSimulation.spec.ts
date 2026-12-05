import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { checkInApi, type CheckInConfig, type SimulationResult } from '@/api/checkIn'
import messages from '@/i18n/checkIn'
import { toCheckInDraft } from '@/utils/checkIn'
import CheckInSimulation from '../CheckInSimulation.vue'

vi.mock('@/api/checkIn', () => ({ checkInApi: { simulate: vi.fn() } }))
enableAutoUnmount(afterEach)

const config: CheckInConfig = {
  enabled: true, audience: 'all', min_daily_spend_cents: 0,
  fixed_enabled: true, weekly_reward_cents: 500, min_reward_cents: 65, max_reward_cents: 78,
  incentive_enabled: true, threshold_cents: 10_000, rebate_bps: 500, credit_valid_days: 7, budget_alert_cents: 1000,
}

const result: SimulationResult = {
  days: [
    { signed: true, ordinal: 1, spend_cents: 12_000, spend_date: '2026-05-10', fixed_cents: 72, incentive_cents: 600, payout_date: '2026-05-11' },
    { signed: false, ordinal: 0, spend_cents: 15_000, spend_date: '2026-05-11', fixed_cents: 0, incentive_cents: 0 },
    { signed: true, ordinal: 2, spend_cents: 12_000, spend_date: '2026-05-12', fixed_cents: 72, incentive_cents: 600, payout_date: '2026-05-13' },
    { signed: true, ordinal: 3, spend_cents: 9_999, spend_date: '2026-05-13', fixed_cents: 72, incentive_cents: 0 },
    { signed: true, ordinal: 4, spend_cents: 0, spend_date: '2026-05-14', fixed_cents: 71, incentive_cents: 0 },
    { signed: true, ordinal: 5, spend_cents: 11_000, spend_date: '2026-05-15', fixed_cents: 71, incentive_cents: 550, payout_date: '2026-05-16' },
    { signed: true, ordinal: 6, spend_cents: 10_001, spend_date: '2026-05-16', fixed_cents: 71, incentive_cents: 500, payout_date: '2026-05-17' },
  ],
  amounts_cents: [72, 72, 72, 71, 71, 71, 71], fixed_total_cents: 429, incentive_total_cents: 2250,
}

describe('CheckInSimulation', () => {
  it('submits Sunday spending on the Monday row and displays Monday payout', async () => {
    const simulate = vi.mocked(checkInApi.simulate).mockResolvedValueOnce(result)
    const wrapper = mount(CheckInSimulation, {
      props: { draft: toCheckInDraft(config) },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { checkIn: messages.zh, common: { loading: '加载中' } } } })],
      },
    })
    expect(wrapper.text()).toContain('周一行填周日的消费')
    expect(wrapper.text()).toContain('签到当天到账')
    await wrapper.findAll('button').find(button => button.text() === '漏签')!.trigger('click')
    await wrapper.get('input[type="date"]').setValue('2026-05-11')
    const mondaySpend = wrapper.get('input[inputmode="decimal"]')
    expect(mondaySpend.attributes('aria-label')).toBe('周一 · 前一天有效消费（USD）')
    await mondaySpend.setValue('120.00')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(simulate).toHaveBeenCalledWith({
      config, seed: 1, week_start: '2026-05-11',
      days: [
        { signed: true, spend_cents: 12_000 }, { signed: false, spend_cents: 15_000 },
        { signed: true, spend_cents: 12_000 }, { signed: true, spend_cents: 9_999 },
        { signed: true, spend_cents: 0 }, { signed: true, spend_cents: 11_000 }, { signed: true, spend_cents: 10_001 },
      ],
    })
    const table = wrapper.findAll('table')[1]
    expect(table.findAll('thead th').map(header => header.text())).toEqual(['签到日', '签到档位', '消费日期', '有效消费', '固定奖励', '消费激励', '返额到账日（签到当天）'])
    const [monday, tuesday] = table.findAll('tbody tr')
    expect(monday.findAll('td').map(cell => cell.text())).toEqual(['1', '2026-05-10', '$120.00', '$0.72', '$6.00', '2026-05-11'])
    expect(tuesday.findAll('td').map(cell => cell.text())).toEqual(['漏签', '2026-05-11', '$150.00', '$0.00', '$0.00', '—'])
    expect(wrapper.text()).toContain('七个固定奖励档位')
  })

  it('submits the sign-in day’s spending separately and shows a blocked check-in', async () => {
    const simulate = vi.mocked(checkInApi.simulate).mockResolvedValueOnce({ ...result, days: [
      { ...result.days[0], signed: false, ordinal: 0, spend_blocked: true, fixed_cents: 0, incentive_cents: 0, payout_date: undefined },
    ] })
    const wrapper = mount(CheckInSimulation, {
      props: { draft: toCheckInDraft({ ...config, min_daily_spend_cents: 250 }) },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { checkIn: messages.zh, common: { loading: '加载中' } } } })],
      },
    })
    await wrapper.findAll('button').find(button => button.text() === '门槛边界')!.trigger('click')
    await wrapper.get('input[type="date"]').setValue('2026-05-11')
    await wrapper.get('input[aria-label="周一 · 前一天有效消费（USD）"]').setValue('120.00')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(simulate.mock.lastCall![0].days[0]).toEqual({ signed: true, spend_cents: 12_000, today_spend_cents: 249 })
    expect(simulate.mock.lastCall![0].days[1].today_spend_cents).toBe(250)
    expect(wrapper.findAll('table')[1].text()).toContain('未达签到门槛')
  })
})
