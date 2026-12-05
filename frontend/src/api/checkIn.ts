import { apiClient } from './client'

export interface CheckInConfig {
  enabled: boolean
  audience: 'all' | 'recharged'
  min_daily_spend_cents?: number
  fixed_enabled: boolean
  weekly_reward_cents: number
  min_reward_cents: number
  max_reward_cents: number
  incentive_enabled: boolean
  threshold_cents: number
  rebate_bps: number
  credit_valid_days: number
  budget_alert_cents: number
}

export interface CheckInConfigState {
  enabled: boolean
  current: CheckInConfig
  budget_alert?: boolean
}

export interface SimulationDay {
  signed: boolean
  spend_cents: number // Eligible spending on the day before this row's check-in date.
  today_spend_cents?: number // Eligible spending on the check-in date.
}

export interface SimulationResult {
  days: (SimulationDay & {
    spend_blocked?: boolean
    ordinal: number
    spend_date?: string
    fixed_cents: number
    incentive_cents: number
    payout_date?: string
  })[]
  amounts_cents: number[]
  fixed_total_cents: number
  incentive_total_cents: number
}

export interface CheckInStatus {
  available: boolean
  can_sign: boolean
  signed_today: boolean
  date: string
  week_start: string
  next_reset_at: string
  next_day_at?: string
  signed_count: number
  signed_dates: string[] | null
  min_daily_spend_cents?: number
  today_spend_cents: number
  today_fixed_cents: number
  estimated_incentive_cents: number
  today_incentive_cents?: number
  fixed_enabled: boolean
  incentive_enabled: boolean
  weekly_reward_cents: number
  threshold_cents: number
  rebate_bps: number
  credit_available_cents: number
  reason?: string
  today_incentive_status?: RewardStatus
}

export const rewardKinds = ['fixed', 'incentive'] as const
export const rewardStatuses = ['pending', 'not_qualified', 'paid', 'retry'] as const
export type RewardKind = typeof rewardKinds[number]
export type RewardStatus = typeof rewardStatuses[number]

export interface CheckInReward {
  user_id: number
  user_email?: string
  date: string
  spend_date?: string
  kind: RewardKind
  status: RewardStatus
  amount_cents: number
  spend_cents: number
  paid_at: string | null
  expires_at: string | null
  config_version: number
}

export interface RewardsPage {
  items: CheckInReward[] | null
  total: number
  page: number
  page_size: number
}

type PageParams = { page: number; page_size: number }
export type AdminRewardFilters = { user_id?: number; user_email?: string; kind?: RewardKind; status?: RewardStatus; date?: string }

const adminPath = '/admin/sub-services/check-in'
const userPath = '/activities/check-in'

export const checkInApi = {
  async config() {
    return (await apiClient.get<CheckInConfigState>(`${adminPath}/config`)).data
  },
  async saveConfig(config: CheckInConfig) {
    return (await apiClient.put<CheckInConfigState>(`${adminPath}/config`, config)).data
  },
  async simulate(payload: { config: CheckInConfig; days: SimulationDay[]; seed?: number; week_start?: string }) {
    return (await apiClient.post<SimulationResult>(`${adminPath}/simulate`, payload)).data
  },
  async adminRewards(params: PageParams & AdminRewardFilters) {
    return (await apiClient.get<RewardsPage>(`${adminPath}/rewards`, { params })).data
  },
  async list() {
    return (await apiClient.get<{ check_in: CheckInStatus | null }>('/activities')).data.check_in
  },
  async status() {
    return (await apiClient.get<CheckInStatus>(userPath)).data
  },
  async sign() {
    return (await apiClient.post<CheckInStatus>(`${userPath}/sign`)).data
  },
  async rewards(params: PageParams) {
    return (await apiClient.get<RewardsPage>(`${userPath}/rewards`, { params })).data
  },
}
