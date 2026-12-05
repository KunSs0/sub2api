import type { CheckInConfig, CheckInStatus, SimulationDay } from '@/api/checkIn'

export const weekDays = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'] as const
// Keep the browser limits aligned with the check-in API's stored amount and validity bounds.
export const maxMoneyCents = 99_999_999_999_999
const moneyFields = ['min_daily_spend_cents', 'weekly_reward_cents', 'min_reward_cents', 'max_reward_cents', 'threshold_cents', 'budget_alert_cents'] as const
const decimalFields = [...moneyFields, 'rebate_bps'] as const
const numericFields = [...decimalFields, 'credit_valid_days'] as const
export type CheckInDraft = Omit<CheckInConfig, typeof numericFields[number]> & Record<typeof numericFields[number], string>
export type Preset = 'full' | 'missed' | 'boundary'

export function parseHundredths(input: string): number | null {
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(input.trim())
  if (!match) return null
  const amount = Number(`${match[1]}${(match[2] ?? '').padEnd(2, '0')}`)
  return Number.isSafeInteger(amount) ? amount : null
}

export function formatHundredths(value: number): string {
  return `${value < 0 ? '-' : ''}${String(Math.abs(value)).padStart(3, '0').replace(/(\d{2})$/, '.$1')}`
}

export function formatCheckInMoney(value: number): string {
  return `$${formatHundredths(value)}`
}

export function toCheckInDraft(config: CheckInConfig): CheckInDraft {
  return {
    enabled: config.enabled,
    audience: config.audience,
    min_daily_spend_cents: formatHundredths(config.min_daily_spend_cents ?? 0),
    fixed_enabled: config.fixed_enabled,
    incentive_enabled: config.incentive_enabled,
    weekly_reward_cents: formatHundredths(config.weekly_reward_cents),
    min_reward_cents: formatHundredths(config.min_reward_cents),
    max_reward_cents: formatHundredths(config.max_reward_cents),
    threshold_cents: formatHundredths(config.threshold_cents),
    budget_alert_cents: formatHundredths(config.budget_alert_cents),
    rebate_bps: formatHundredths(config.rebate_bps),
    credit_valid_days: String(config.credit_valid_days),
  }
}

export function validateCheckInDraft(draft: CheckInDraft): { config: CheckInConfig } | { error: string } {
  const { credit_valid_days, ...rest } = draft
  const days = Number(credit_valid_days)
  if (!/^\d+$/.test(credit_valid_days.trim()) || !Number.isSafeInteger(days) || days < 1 || days > 36_500) return { error: 'validDays' }
  const parsed = {} as Record<typeof decimalFields[number], number>
  for (const key of decimalFields) {
    const value = parseHundredths(draft[key])
    if (value === null || value > maxMoneyCents) return { error: 'decimal' }
    parsed[key] = value
  }
  if (draft.enabled && !draft.fixed_enabled && !draft.incentive_enabled) return { error: 'rewardRequired' }
  if (parsed.rebate_bps > 10_000 || (draft.incentive_enabled && parsed.rebate_bps === 0)) return { error: 'rebateRange' }
  if (draft.fixed_enabled && (!parsed.min_reward_cents || parsed.min_reward_cents > Math.floor(parsed.weekly_reward_cents / 7) || parsed.max_reward_cents < Math.ceil(parsed.weekly_reward_cents / 7))) return { error: 'fixedRange' }
  return { config: { ...rest, ...parsed, credit_valid_days: days } }
}

export function presetDays(preset: Preset, threshold: number): SimulationDay[] {
  const below = Math.max(0, threshold - 1)
  const above = (extra: number) => Math.min(maxMoneyCents, threshold + extra)
  const amounts = preset === 'boundary' ? [below, threshold, above(1), above(2000), 0, threshold, above(1)] : [threshold, above(5000), above(2000), below, 0, above(1000), above(1)]
  return amounts.map((spend_cents, index) => ({ signed: preset !== 'missed' || index !== 1, spend_cents }))
}

// Treat the server's YYYY-MM-DD as a calendar label, not a local-midnight instant.
export function addBusinessDays(date: string, days: number): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return ''
  const calendar = new Date(`${date}T00:00:00Z`)
  if (!Number.isFinite(calendar.getTime()) || date.startsWith('0000-') || calendar.toISOString().slice(0, 10) !== date) return ''
  calendar.setUTCDate(calendar.getUTCDate() + days)
  return calendar.getUTCFullYear() > 9999 ? '' : calendar.toISOString().slice(0, 10)
}

export function isSimulationMonday(date: string): boolean {
  return !!addBusinessDays(date, 7) && new Date(`${date}T00:00:00Z`).getUTCDay() === 1
}

export function canCheckInToday(status: CheckInStatus | null): boolean {
  return !!status?.available && status.can_sign && !status.signed_today
}

export function checkInReason(status: CheckInStatus): string {
  switch (status.reason) {
    case 'disabled': return 'disabled'
    case 'insufficient_spend': return 'insufficientSpend'
    case 'recharge_required':
    case 'not_recharged':
    case 'ineligible': return 'ineligible'
    default: return status.available ? 'ineligible' : 'unavailable'
  }
}
