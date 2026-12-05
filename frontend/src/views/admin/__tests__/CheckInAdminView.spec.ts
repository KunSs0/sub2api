import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { checkInApi, type CheckInConfig, type CheckInConfigState, type CheckInReward } from '@/api/checkIn'
import UserBalanceHistoryModal from '@/components/admin/user/UserBalanceHistoryModal.vue'
import messages from '@/i18n/checkIn'
import CheckInAdminView from '../CheckInAdminView.vue'

const { refreshAfterConfigSave, getUserById, getUserBalanceHistory, showError } = vi.hoisted(() => ({
  refreshAfterConfigSave: vi.fn(), getUserById: vi.fn(), getUserBalanceHistory: vi.fn(), showError: vi.fn(),
}))
const route = reactive<{ query: { tab?: string } }>({ query: {} })
vi.mock('@/api/checkIn', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/checkIn')>()
  return { ...actual, checkInApi: { ...actual.checkInApi, config: vi.fn(), saveConfig: vi.fn(), adminRewards: vi.fn() } }
})
vi.mock('@/api/admin', () => ({ adminAPI: { users: { getById: getUserById, getUserBalanceHistory } } }))
vi.mock('@/components/common/BaseDialog.vue', () => ({
  default: { props: ['show'], template: '<div v-if="show" role="dialog"><slot /></div>' },
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError }) }))
vi.mock('@/stores/checkIn', () => ({ useCheckInStore: () => ({ refreshAfterConfigSave }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('../CheckInSimulation.vue', () => ({ default: { render: () => null } }))
vi.mock('vue-router', () => ({ RouterLink: { template: '<a><slot /></a>' }, useRoute: () => route }))

const config: CheckInConfig = {
  enabled: false, audience: 'all',
  fixed_enabled: true, weekly_reward_cents: 500, min_reward_cents: 65, max_reward_cents: 78,
  incentive_enabled: true, threshold_cents: 10_000, rebate_bps: 500, credit_valid_days: 7, budget_alert_cents: 1000,
}

function mountView() {
  return mount(CheckInAdminView, {
    global: {
      stubs: { Pagination: true },
      plugins: [createI18n({ legacy: false, locale: 'en', messages: {
        en: {
          checkIn: messages.en,
          admin: {
            subServices: { title: 'Sub services' },
            usage: { user: 'User', clickToViewBalance: 'View balance', failedToLoadUser: 'Could not load user' },
            users: {
              balanceHistoryTitle: 'Balance history', createdAt: 'Created at', currentBalance: 'Current balance',
              totalRecharged: 'Total recharged', noBalanceHistory: 'No balance history', allTypes: 'All types',
              typeBalance: 'Balance', typeAffiliateBalance: 'Affiliate balance', typeAdminBalance: 'Balance adjustment',
              typeConcurrency: 'Concurrency', typeAdminConcurrency: 'Concurrency adjustment', typeSubscription: 'Subscription',
              deposit: 'Deposit', withdraw: 'Withdraw',
            },
          },
          common: { loading: 'Loading', refresh: 'Refresh', enabled: 'enabled', disabled: 'disabled', save: 'Save' },
        },
      } })],
    },
  })
}

function reward(user_id: number, user_email?: string): CheckInReward {
  return { user_id, user_email, date: '2026-12-05', kind: 'fixed', status: 'paid', amount_cents: 69, spend_cents: 0, paid_at: null, expires_at: null, config_version: 3 }
}

describe('CheckInAdminView', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    route.query = {}
  })

  it('edits current rules in one form and refreshes user status after saving', async () => {
    vi.mocked(checkInApi.config).mockResolvedValueOnce({ enabled: false, current: config })
    const enabledConfig = { ...config, enabled: true, weekly_reward_cents: 520, min_daily_spend_cents: 250 }
    let finishSave!: (value: CheckInConfigState) => void
    vi.mocked(checkInApi.saveConfig).mockReturnValueOnce(new Promise(resolve => { finishSave = resolve }))
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.findAll('form')).toHaveLength(1)
    const form = wrapper.get('form')
    expect(form.find('input[type="date"]').exists()).toBe(false)
    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual([messages.en.draft])
    expect(form.text()).toContain('All changes take effect immediately when saved.')
    expect(form.text()).toContain(messages.en.weeklyHint)

    const weekly = form.findAll('label').find(label => label.text().startsWith(messages.en.weeklyInput))!.get('input')
    const minimum = form.findAll('label').find(label => label.text().startsWith(messages.en.minDailySpend))!.get('input')
    expect(weekly.element.value).toBe('5.00')
    expect(minimum.element.value).toBe('0.00')
    await form.get('input[type="checkbox"]').setValue(true)
    await weekly.setValue('5.2')
    await minimum.setValue('2.50')
    await form.trigger('submit')
    expect(checkInApi.saveConfig).toHaveBeenCalledTimes(1)
    expect(checkInApi.saveConfig).toHaveBeenCalledWith(enabledConfig)
    expect(refreshAfterConfigSave).not.toHaveBeenCalled()

    finishSave({ enabled: true, current: enabledConfig, budget_alert: true })
    await flushPromises()
    expect(refreshAfterConfigSave).toHaveBeenCalledTimes(1)
    expect(weekly.element.value).toBe('5.20')
    expect(form.get('[role="status"]').text()).toBe('Rules saved and applied immediately. Check-in is now enabled.')
    expect(wrapper.text()).toContain(messages.en.budgetWarning)
    wrapper.unmount()
  })

  it('opens the existing read-only user card from reward history', async () => {
    route.query = { tab: 'rewards' }
    vi.mocked(checkInApi.adminRewards).mockResolvedValue({
      items: [reward(42, 'member@example.test'), reward(9)], total: 2, page: 1, page_size: 20,
    })
    const user = { id: 42, email: 'member@example.test', balance: 12.5, created_at: '2026-12-01T12:00:00Z' }
    getUserById.mockResolvedValueOnce(user).mockRejectedValueOnce(new Error('user not found'))
    getUserBalanceHistory.mockResolvedValueOnce({ items: [], total: 0, total_recharged: 20 })
    const wrapper = mountView()
    await flushPromises()

    const modal = wrapper.getComponent(UserBalanceHistoryModal)
    expect(modal.props('show')).toBe(false)
    expect(wrapper.get('th').text()).toBe('User')
    const rows = wrapper.findAll('tbody tr')
    const links = wrapper.findAll('tbody button')
    expect(links.map(link => link.text())).toEqual([user.email, '#9'])
    expect(rows[0].get('td').text()).toContain('#42')
    expect(rows[0].findAll('td')).toHaveLength(wrapper.findAll('th').length)
    await links[0].trigger('click')
    await flushPromises()
    expect(getUserById).toHaveBeenNthCalledWith(1, 42, true)
    expect(getUserBalanceHistory).toHaveBeenCalledWith(42, 1, 15, undefined)
    expect(modal.props()).toMatchObject({ show: true, user, hideActions: true })
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain(user.email)
    expect(dialog.text()).toContain('$12.50')
    expect(dialog.text()).not.toMatch(/Deposit|Withdraw/)

    modal.vm.$emit('close')
    await flushPromises()
    expect(modal.props()).toMatchObject({ show: false, user: null })

    await links[1].trigger('click')
    await flushPromises()
    expect(getUserById).toHaveBeenNthCalledWith(2, 9, true)
    expect(modal.props('show')).toBe(false)
    expect(showError).toHaveBeenCalledWith('Could not load user')
    wrapper.unmount()
  })

  it('filters reward history by account ID or full email', async () => {
    route.query = { tab: 'rewards' }
    vi.mocked(checkInApi.adminRewards).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    const wrapper = mountView()
    await flushPromises()
    const form = wrapper.get('form')
    const account = form.get('input:not([type="date"])')

    await account.setValue('  Member@example.test  ')
    await form.trigger('submit')
    await flushPromises()
    expect(checkInApi.adminRewards).toHaveBeenLastCalledWith(expect.objectContaining({
      page: 1, user_id: undefined, user_email: 'Member@example.test',
    }))

    await account.setValue('42')
    await form.trigger('submit')
    await flushPromises()
    expect(checkInApi.adminRewards).toHaveBeenLastCalledWith(expect.objectContaining({
      page: 1, user_id: 42, user_email: undefined,
    }))
    wrapper.unmount()
  })
})
