import { describe, expect, it } from 'vitest'
import type { CheckInConfig } from '@/api/checkIn'
import { addBusinessDays, formatHundredths, isSimulationMonday, parseHundredths, presetDays, toCheckInDraft, validateCheckInDraft } from '@/utils/checkIn'

const config: CheckInConfig = {
  enabled: true, audience: 'all', min_daily_spend_cents: 0,
  fixed_enabled: true, weekly_reward_cents: 500, min_reward_cents: 65, max_reward_cents: 78,
  incentive_enabled: true, threshold_cents: 10_000, rebate_bps: 500, credit_valid_days: 7, budget_alert_cents: 0,
}

describe('check-in form inputs', () => {
  it('converts directly to cents or basis points without floating-point rounding', () => {
    expect(parseHundredths('100.01')).toBe(10_001)
    expect(parseHundredths('5.05')).toBe(505)
    expect(formatHundredths(99_999_999_999_999)).toBe('999999999999.99')
    for (const input of ['1.001', '1e2', '-1', '', '90071992547409.92']) expect(parseHundredths(input)).toBeNull()
    expect(validateCheckInDraft(toCheckInDraft(config))).toEqual({ config })
  })

  it('drops legacy activity dates when reading and submitting the draft', () => {
    const legacy = { ...config, min_daily_spend_cents: undefined, start_date: '2026-08-17', end_date: '2026-08-16' }
    const draft = toCheckInDraft(legacy)
    expect(draft.min_daily_spend_cents).toBe('0.00')
    expect(draft).not.toHaveProperty('start_date')
    expect(draft).not.toHaveProperty('end_date')
    expect(validateCheckInDraft(draft)).toEqual({ config })
  })

  it('validates enabled rules, fixed ranges, and rebate constraints', () => {
    const draft = toCheckInDraft(config)
    expect(validateCheckInDraft({ ...draft, fixed_enabled: false, incentive_enabled: false })).toEqual({ error: 'rewardRequired' })
    expect(validateCheckInDraft({ ...draft, weekly_reward_cents: '5.47' })).toEqual({ error: 'fixedRange' })
    expect(validateCheckInDraft({ ...draft, rebate_bps: '100.01' })).toEqual({ error: 'rebateRange' })
    expect(validateCheckInDraft({ ...draft, min_daily_spend_cents: '-1' })).toEqual({ error: 'decimal' })
    expect(validateCheckInDraft({ ...draft, min_daily_spend_cents: '2.50' })).toEqual({ config: { ...config, min_daily_spend_cents: 250 } })
    expect(validateCheckInDraft({ ...draft, credit_valid_days: '36501' })).toEqual({ error: 'validDays' })
  })
})

describe('sample and business calendars', () => {
  it('uses seven days including a real missed day and values one cent apart around the threshold', () => {
    expect(presetDays('full', 10_000).every(day => day.signed)).toBe(true)
    expect(presetDays('missed', 10_000).filter(day => day.signed)).toHaveLength(6)
    expect(presetDays('missed', 10_000)[1]).toEqual({ signed: false, spend_cents: 15_000 })
    expect(presetDays('boundary', 10_000).slice(0, 3).map(day => day.spend_cents)).toEqual([9999, 10_000, 10_001])
  })

  it('calculates calendar labels and checks simulation starts without local time zone conversion', () => {
    expect(addBusinessDays('2026-11-01', 1)).toBe('2026-11-02')
    expect(addBusinessDays('2026-12-31', 1)).toBe('2027-01-01')
    expect(addBusinessDays('2026-02-30', 1)).toBe('')
    expect(isSimulationMonday('2026-11-02')).toBe(true)
    expect(isSimulationMonday('2026-11-03')).toBe(false)
  })
})
