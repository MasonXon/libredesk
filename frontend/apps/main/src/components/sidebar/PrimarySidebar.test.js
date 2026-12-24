// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'

const mocks = vi.hoisted(() => ({
  sidebar: {
    state: { value: 'collapsed' },
    isMobile: { value: false },
    setOpenMobile: vi.fn(),
    toggleSidebar: vi.fn()
  },
  userStore: {
    user: { availability_status: 'online' },
    can: () => true,
    teams: []
  },
  portalStore: { isContact: false },
  appSettingsStore: { settings: { 'app.version': '1.0.0' }, public_config: {} },
  viewStore: { views: [] },
  sharedViewStore: { sharedViewList: [] },
  conversationStore: { sidebarCounts: { views: {} } }
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key, count) => (count ? `${key}:${count}` : key) })
}))
vi.mock('@shared-ui/components/ui/sidebar', () => ({ useSidebar: () => mocks.sidebar }))
vi.mock('@shared-ui/components/ui/collapsible', () => ({
  Collapsible: { template: '<div><slot /></div>' },
  CollapsibleContent: { template: '<div><slot /></div>' },
  CollapsibleTrigger: { template: '<div><slot /></div>' }
}))
vi.mock('@shared-ui/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<div><slot /></div>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' }
}))
vi.mock('@shared-ui/components/ui/alert-dialog', () => ({
  AlertDialog: { template: '<div><slot /></div>' },
  AlertDialogAction: { template: '<button><slot /></button>' },
  AlertDialogCancel: { template: '<button><slot /></button>' },
  AlertDialogContent: { template: '<div><slot /></div>' },
  AlertDialogDescription: { template: '<p><slot /></p>' },
  AlertDialogFooter: { template: '<div><slot /></div>' },
  AlertDialogHeader: { template: '<div><slot /></div>' },
  AlertDialogTitle: { template: '<h2><slot /></h2>' }
}))
vi.mock('@main/components/BetaBadge.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@main/components/sidebar/PrimaryNavItems.vue', () => ({
  default: { template: '<nav />' }
}))
vi.mock('@main/composables/useInboxNavigation', () => ({
  useInboxNavigation: () => ({ navigateToTeamInbox: vi.fn(), navigateToViewInbox: vi.fn() })
}))
vi.mock('@main/composables/useEmitter', () => ({
  useEmitter: () => ({ on: vi.fn(), off: vi.fn(), emit: vi.fn() })
}))
vi.mock('@main/stores/user', () => ({ useUserStore: () => mocks.userStore }))
vi.mock('@main/stores/portal', () => ({ usePortalStore: () => mocks.portalStore }))
vi.mock('@main/stores/appSettings', () => ({ useAppSettingsStore: () => mocks.appSettingsStore }))
vi.mock('@main/stores/view', () => ({ useViewStore: () => mocks.viewStore }))
vi.mock('@main/stores/sharedView', () => ({ useSharedViewStore: () => mocks.sharedViewStore }))
vi.mock('@main/stores/conversation', () => ({
  useConversationStore: () => mocks.conversationStore
}))
vi.mock('@main/api', () => ({ default: { deleteView: vi.fn() } }))
vi.mock('@shared-ui/utils/http.js', () => ({ handleHTTPError: (error) => error }))

import PrimarySidebar from './PrimarySidebar.vue'

const routes = [
  '/account/profile',
  '/account/preferences',
  '/account/notifications',
  '/inboxes/all',
  '/admin/general',
  '/portal/tickets',
  '/portal/account/profile',
  '/portal/account/preferences'
].map((path) => ({ path, component: { template: '<div />' } }))

let app
let root
let router

const sectionNav = () => root.querySelector('nav[aria-label="Section navigation"]')
const accountLinks = () => [
  ...root.querySelectorAll('nav[aria-label="Section navigation"] a.app-nav-item')
]

const unmountSidebar = () => {
  app?.unmount()
  root?.remove()
  app = null
  root = null
}

const mountSidebar = async (path, { collapsed = true, portal = false } = {}) => {
  mocks.sidebar.state.value = collapsed ? 'collapsed' : 'expanded'
  mocks.portalStore.isContact = portal
  router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()

  root = document.createElement('div')
  document.body.append(root)
  app = createApp({ render: () => h(PrimarySidebar) })
  app.use(router)
  app.mount(root)
  await nextTick()
}

afterEach(() => {
  unmountSidebar()
  vi.clearAllMocks()
})

describe('PrimarySidebar account navigation', () => {
  it('keeps agent account links reachable as icons when collapsed', async () => {
    await mountSidebar('/account/profile')

    expect(sectionNav()).not.toBeNull()
    expect(root.querySelector('.app-nav-label')).toBeNull()
    const links = accountLinks()
    expect(links.map((link) => link.getAttribute('href'))).toEqual([
      '/account/profile',
      '/account/preferences',
      '/account/notifications'
    ])
    expect(links.map((link) => link.getAttribute('title'))).toEqual([
      'globals.terms.profile:1',
      'globals.terms.preferences:1',
      'globals.terms.notification:2'
    ])
    expect(links.map((link) => link.getAttribute('aria-label'))).toEqual([
      'globals.terms.profile:1',
      'globals.terms.preferences:1',
      'globals.terms.notification:2'
    ])
    expect(links.map((link) => link.getAttribute('aria-current'))).toEqual(['page', null, null])
    for (const link of links) {
      expect(link.classList.contains('justify-center')).toBe(true)
      expect(link.classList.contains('px-0')).toBe(true)
      expect(link.textContent.trim()).toBe('')
    }
  })

  it('shows agent account labels without collapsed attributes when expanded', async () => {
    await mountSidebar('/account/profile', { collapsed: false })

    expect(root.querySelector('.app-nav-label').textContent).toBe('globals.terms.account')
    const links = accountLinks()
    expect(links.map((link) => link.textContent.trim())).toEqual([
      'globals.terms.profile:1',
      'globals.terms.preferences:1',
      'globals.terms.notification:2'
    ])
    expect(links.map((link) => link.getAttribute('title'))).toEqual([null, null, null])
    expect(links.map((link) => link.getAttribute('aria-label'))).toEqual([null, null, null])
  })

  it('does not render the section nav on other collapsed agent pages', async () => {
    for (const path of ['/inboxes/all', '/admin/general']) {
      await mountSidebar(path)
      expect(sectionNav()).toBeNull()
      unmountSidebar()
    }
  })

  it('keeps portal account links reachable as icons when collapsed', async () => {
    await mountSidebar('/portal/account/profile', { portal: true })

    expect(sectionNav()).not.toBeNull()
    expect(root.querySelector('.app-nav-label')).toBeNull()
    const links = accountLinks()
    expect(links.map((link) => link.getAttribute('href'))).toEqual([
      '/portal/account/profile',
      '/portal/account/preferences'
    ])
    expect(links.map((link) => link.getAttribute('title'))).toEqual([
      'globals.terms.profile:1',
      'globals.terms.preferences:1'
    ])
    expect(links.map((link) => link.getAttribute('aria-current'))).toEqual(['page', null])
    for (const link of links) {
      expect(link.classList.contains('justify-center')).toBe(true)
      expect(link.textContent.trim()).toBe('')
    }
  })

  it('shows portal account labels when expanded', async () => {
    await mountSidebar('/portal/account/profile', { collapsed: false, portal: true })

    expect(root.querySelector('.app-nav-label').textContent).toBe('globals.terms.account')
    const links = accountLinks()
    expect(links.map((link) => link.textContent.trim())).toEqual([
      'globals.terms.profile:1',
      'globals.terms.preferences:1'
    ])
  })

  it('does not render the section nav on other portal pages', async () => {
    await mountSidebar('/portal/tickets', { portal: true })
    expect(sectionNav()).toBeNull()
  })
})
