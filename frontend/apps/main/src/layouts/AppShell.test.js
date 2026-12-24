// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'

const mocks = vi.hoisted(() => ({
  portalStore: { isContact: false },
  conversationStore: {
    fetchSidebarCounts: vi.fn(),
    fetchViewCount: vi.fn(),
    resetConversations: vi.fn(),
    fetchConversationsList: vi.fn()
  },
  emitter: { on: vi.fn(), off: vi.fn(), emit: vi.fn() }
}))

vi.mock('@vueuse/core', () => ({
  useStorage: (_key, defaultValue) => ({ value: defaultValue }),
  useDocumentVisibility: () => ({ value: 'visible' }),
  useIntervalFn: () => ({ pause: vi.fn(), resume: vi.fn() })
}))
vi.mock('@shared-ui/composables', async () => {
  const { ref } = await import('vue')
  return { useIsMobile: () => ref(true) }
})
vi.mock('@shared-ui/components/ui/sidebar', () => ({
  Sidebar: { template: '<aside><slot /></aside>' },
  SidebarMenu: { template: '<div><slot /></div>' },
  SidebarMenuItem: { template: '<div><slot /></div>' },
  SidebarProvider: { template: '<div><slot /></div>' }
}))
vi.mock('@main/components/layout/AppTopbar.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@main/components/sidebar/PrimarySidebar.vue', () => ({
  default: { template: '<div data-test="primary-sidebar" />' }
}))
vi.mock('@main/components/sidebar/PrimaryNavItems.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@main/components/sidebar/SidebarSectionNav.vue', () => ({
  default: { template: '<div data-test="section-nav" />' }
}))
vi.mock('@main/components/sidebar/SidebarNavUser.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@main/components/sidebar/NotificationBell.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@main/components/layout/PageHeader.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@main/components/banner/AdminBanner.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@main/components/banner/ConnectionBanner.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@main/components/banner/TwoFactorGraceBanner.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@main/features/view/ViewForm.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@main/stores/appSettings', () => ({
  useAppSettingsStore: () => ({ public_config: {}, settings: {} })
}))
vi.mock('@main/stores/view', () => ({ useViewStore: () => ({ views: [], fetchViews: vi.fn() }) }))
vi.mock('@main/stores/portal', () => ({ usePortalStore: () => mocks.portalStore }))
vi.mock('@main/stores/conversation', () => ({
  useConversationStore: () => mocks.conversationStore
}))
vi.mock('@main/composables/useEmitter', () => ({ useEmitter: () => mocks.emitter }))
vi.mock('@shared-ui/utils/brand', () => ({ resolveBrandName: () => 'CSGHub' }))

import AppShell from './AppShell.vue'

const routes = [
  '/account/profile',
  '/admin/general',
  '/portal/tickets',
  '/portal/account/profile'
].map((path) => ({ path, component: { template: '<div />' } }))

let app
let root

const unmountShell = () => {
  app?.unmount()
  root?.remove()
  app = null
  root = null
}

const mountShell = async (path, portal) => {
  mocks.portalStore.isContact = portal
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()

  root = document.createElement('div')
  document.body.append(root)
  app = createApp({ render: () => h(AppShell) })
  app.use(router)
  app.mount(root)
  await nextTick()
}

afterEach(() => {
  unmountShell()
  vi.clearAllMocks()
})

describe('AppShell mobile section navigation', () => {
  it('shows portal account navigation in the mobile sidebar', async () => {
    await mountShell('/portal/account/profile', true)

    expect(root.querySelector('[data-test="section-nav"]')).not.toBeNull()
  })

  it('keeps section navigation hidden on other portal mobile pages', async () => {
    await mountShell('/portal/tickets', true)

    expect(root.querySelector('[data-test="section-nav"]')).toBeNull()
  })

  it('keeps section navigation hidden on admin mobile pages', async () => {
    await mountShell('/admin/general', false)

    expect(root.querySelector('[data-test="section-nav"]')).toBeNull()
  })

  it('keeps agent account navigation in the mobile sidebar', async () => {
    await mountShell('/account/profile', false)

    expect(root.querySelector('[data-test="section-nav"]')).not.toBeNull()
  })
})
