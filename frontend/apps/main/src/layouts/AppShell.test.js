// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
  emitter: { on: vi.fn(), off: vi.fn(), emit: vi.fn() },
  sidebarStorage: null,
  mediumViewport: null,
  mobileViewport: null
}))

vi.mock('@vueuse/core', async () => {
  const { ref } = await import('vue')
  mocks.sidebarStorage = ref(false)
  mocks.mediumViewport = ref(false)
  return {
    useStorage: () => mocks.sidebarStorage,
    useMediaQuery: () => mocks.mediumViewport,
    useDocumentVisibility: () => ref('visible'),
    useIntervalFn: () => ({ pause: vi.fn(), resume: vi.fn() })
  }
})
vi.mock('@shared-ui/composables', async () => {
  const { ref } = await import('vue')
  mocks.mobileViewport = ref(true)
  return { useIsMobile: () => mocks.mobileViewport }
})
vi.mock('@shared-ui/components/ui/sidebar', () => ({
  Sidebar: { template: '<aside data-test="mobile-sidebar"><slot /></aside>' },
  SidebarMenu: { template: '<div><slot /></div>' },
  SidebarMenuItem: { template: '<div><slot /></div>' },
  SidebarProvider: {
    props: { open: { type: Boolean, required: false, default: undefined } },
    emits: ['update:open'],
    template: `
      <div
        data-test="provider"
        :data-open="open === undefined ? 'undefined' : String(open)"
        :data-open-type="typeof open"
      >
        <button type="button" data-test="toggle-provider" @click="$emit('update:open', !open)">
          toggle
        </button>
        <slot />
      </div>
    `
  }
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

beforeEach(() => {
  mocks.sidebarStorage.value = false
  mocks.mediumViewport.value = false
  mocks.mobileViewport.value = true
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

describe('AppShell primary sidebar', () => {
  const providerOpen = () => root.querySelector('[data-test="provider"]').getAttribute('data-open')
  const providerOpenType = () =>
    root.querySelector('[data-test="provider"]').getAttribute('data-open-type')

  it('auto-collapses in medium viewports even when the stored preference is open', async () => {
    mocks.mobileViewport.value = false
    mocks.mediumViewport.value = true
    mocks.sidebarStorage.value = true
    await mountShell('/account/profile', false)

    expect(providerOpen()).toBe('false')
    expect(providerOpenType()).toBe('boolean')
    expect(root.querySelector('[data-test="primary-sidebar"]')).not.toBeNull()
    expect(root.querySelector('[data-test="mobile-sidebar"]')).toBeNull()
  })

  it('uses the stored preference on wide viewports', async () => {
    mocks.mobileViewport.value = false
    mocks.sidebarStorage.value = true
    await mountShell('/account/profile', false)

    expect(providerOpen()).toBe('true')
    expect(providerOpenType()).toBe('boolean')
  })

  it('keeps a medium-width toggle in memory and restores the stored preference after leaving medium', async () => {
    mocks.mobileViewport.value = false
    mocks.mediumViewport.value = true
    await mountShell('/account/profile', false)

    expect(providerOpen()).toBe('false')
    expect(providerOpenType()).toBe('boolean')
    root.querySelector('[data-test="toggle-provider"]').click()
    await nextTick()
    expect(providerOpen()).toBe('true')
    expect(mocks.sidebarStorage.value).toBe(false)

    mocks.mediumViewport.value = false
    await nextTick()
    expect(providerOpen()).toBe('false')
  })

  it('restores the stored open preference after manual toggles in medium viewports', async () => {
    mocks.mobileViewport.value = false
    mocks.sidebarStorage.value = true
    await mountShell('/account/profile', false)

    expect(providerOpen()).toBe('true')
    expect(providerOpenType()).toBe('boolean')

    mocks.mediumViewport.value = true
    await nextTick()
    expect(providerOpen()).toBe('false')

    root.querySelector('[data-test="toggle-provider"]').click()
    await nextTick()
    expect(providerOpen()).toBe('true')
    expect(mocks.sidebarStorage.value).toBe(true)

    root.querySelector('[data-test="toggle-provider"]').click()
    await nextTick()
    expect(providerOpen()).toBe('false')
    expect(mocks.sidebarStorage.value).toBe(true)

    mocks.mediumViewport.value = false
    await nextTick()
    expect(providerOpen()).toBe('true')
    expect(mocks.sidebarStorage.value).toBe(true)
  })

  it('clears the medium-width override after a mobile round trip', async () => {
    mocks.mobileViewport.value = false
    mocks.mediumViewport.value = true
    mocks.sidebarStorage.value = true
    await mountShell('/account/profile', false)

    expect(providerOpen()).toBe('false')
    root.querySelector('[data-test="toggle-provider"]').click()
    await nextTick()
    expect(providerOpen()).toBe('true')

    mocks.mobileViewport.value = true
    mocks.mediumViewport.value = false
    await nextTick()
    expect(root.querySelector('[data-test="primary-sidebar"]')).toBeNull()
    expect(root.querySelector('[data-test="mobile-sidebar"]')).not.toBeNull()

    mocks.mobileViewport.value = false
    mocks.mediumViewport.value = true
    await nextTick()
    expect(providerOpen()).toBe('false')
    expect(mocks.sidebarStorage.value).toBe(true)
  })

  it('keeps the mobile offcanvas sidebar independent of the stored preference', async () => {
    mocks.sidebarStorage.value = true
    await mountShell('/account/profile', false)

    expect(providerOpenType()).toBe('boolean')
    expect(root.querySelector('[data-test="primary-sidebar"]')).toBeNull()
    expect(root.querySelector('[data-test="mobile-sidebar"]')).not.toBeNull()
  })
})
