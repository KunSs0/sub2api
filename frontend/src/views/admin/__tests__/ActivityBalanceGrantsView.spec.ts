import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import type { ActivityBalanceGrant } from '@/api/admin/subServices'
import messages from '@/i18n/checkIn'
import ActivityBalanceGrantsView from '../ActivityBalanceGrantsView.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn() } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('@/components/common/Pagination.vue', () => ({ default: { render: () => null } }))
vi.mock('vue-router', () => ({ RouterLink: { template: '<a><slot /></a>' } }))

const record: ActivityBalanceGrant = {
  id: 1, user_id: 42, cause: 'promo_code', source_no: '101', amount: '0.12345678', balance_type: 'ordinary',
  granted_at: '2025-01-01T00:00:00Z', expires_at: null,
}

describe('ActivityBalanceGrantsView', () => {
  it('renders original grant precision and sends cause, source and account filters', async () => {
    const get = vi.mocked(apiClient.get)
    get.mockResolvedValueOnce({ data: { items: [record], total: 1, page: 1, page_size: 20 } })
    get.mockResolvedValueOnce({ data: { items: [], total: 0, page: 1, page_size: 20 } })
    const wrapper = mount(ActivityBalanceGrantsView, {
      global: {
        plugins: [createI18n({ legacy: false, locale: 'en', messages: {
          en: { checkIn: messages.en, admin: { subServices: { title: 'Sub services' } }, common: { loading: 'Loading', refresh: 'Refresh' } },
        } })],
      },
    })
    await flushPromises()
    expect(wrapper.get('tbody').text()).toContain('Promo code')
    expect(wrapper.get('tbody').text()).toContain('0.12345678')
    expect(wrapper.get('tbody').text()).toContain('101')

    const [user, source] = wrapper.findAll('input')
    await user.setValue('42')
    await source.setValue('1:2025-01-01')
    await wrapper.get('select').setValue('check_in_incentive')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('/admin/sub-services/balance-grants', {
      params: { user_id: '42', source_no: '1:2025-01-01', cause: 'check_in_incentive', page: 1, page_size: 20 },
    })
    expect(wrapper.text()).toContain('No matching grants.')
    wrapper.unmount()
  })
})
