import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, reactive, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import AppSidebar from '../AppSidebar.vue'

const app = reactive({ backendModeEnabled: false, sidebarCollapsed: false, sidebarScrollTop: 0 })
const auth = reactive({ isAdmin: false, isSimpleMode: false })
const activity = reactive<{ status: { available: boolean } | null; showDot: boolean }>({ status: null, showDot: false })

vi.mock('@/stores', () => ({
  useAdminSettingsStore: () => ({ fetch: vi.fn(), customMenuItems: [] }),
  useAppStore: () => app,
  useAuthStore: () => auth,
  useOnboardingStore: () => ({ isCurrentStep: () => false }),
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores/checkIn', () => ({ useCheckInStore: () => activity }))
vi.mock('@/composables/useBatchImageAccess', () => ({
  useBatchImageAccess: () => ({ canUseBatchImage: ref(false), refreshBatchImageAccess: vi.fn() }),
}))
vi.mock('@/components/common/VersionBadge.vue', () => ({ default: { render: () => null } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

async function mountSidebar(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:pathMatch(.*)*', component: { render: () => null } }],
  })
  await router.push(path)
  return mount(AppSidebar, { global: { plugins: [router] } })
}

describe('AppSidebar check-in navigation', () => {
  const groupLink = 'a[href="/activities"]'
  const checkInLink = 'a[href="/activities/check-in"]'
  const dot = '[role="img"][aria-label="checkIn.availableToday"]'

  beforeEach(() => {
    auth.isSimpleMode = false
    app.sidebarCollapsed = false
    activity.status = { available: true }
    activity.showDot = true
  })

  it.each([true, false])('shares the activity links, highlight, and dot (admin=%s)', async (isAdmin) => {
    auth.isAdmin = isAdmin
    app.backendModeEnabled = isAdmin
    const wrapper = await mountSidebar('/activities/check-in')
    const group = wrapper.get(groupLink)
    const child = wrapper.get(checkInLink)
    const title = group.element.closest('.sidebar-section')?.querySelector('.sidebar-section-title')
    expect(title?.textContent?.trim()).toBe(isAdmin ? 'nav.myAccount' : undefined)
    expect(wrapper.findAll(groupLink)).toHaveLength(1)
    expect(group.classes()).toContain('sidebar-link-highlight')
    expect(group.classes()).toContain('sidebar-link-active')
    expect(child.classes()).toContain('sidebar-link-active')
    expect(child.find(dot).exists()).toBe(true)
    expect(group.find(dot).exists()).toBe(false)

    await wrapper.get('button[aria-label="checkIn.activities · nav.collapse"]').trigger('click')
    expect(wrapper.find(checkInLink).exists()).toBe(false)
    expect(group.find(dot).exists()).toBe(true)

    activity.showDot = false
    await nextTick()
    expect(wrapper.find(dot).exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([true, false])('hides the activity group when unavailable (admin=%s)', async (isAdmin) => {
    auth.isAdmin = isAdmin
    app.backendModeEnabled = isAdmin
    const wrapper = await mountSidebar('/activities')
    expect(wrapper.find(groupLink).exists()).toBe(true)
    activity.status = { available: false }
    activity.showDot = false
    await nextTick()
    expect(wrapper.find(groupLink).exists()).toBe(false)
    expect(wrapper.find(checkInLink).exists()).toBe(false)
    expect(wrapper.find(dot).exists()).toBe(false)
    wrapper.unmount()
  })
})