// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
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
vi.mock('@shared-ui/components/ui/popover', async () => {
  const { computed, h, inject, provide, Teleport } = await import('vue')
  const contextKey = Symbol('popover')
  return {
    Popover: {
      props: {
        open: { type: Boolean, default: false },
        modal: { type: Boolean, default: false }
      },
      emits: ['update:open'],
      setup(props, { emit, slots }) {
        provide(contextKey, {
          open: computed(() => props.open),
          setOpen: (value) => emit('update:open', value)
        })
        return () => h('div', slots.default?.())
      }
    },
    PopoverTrigger: {
      inheritAttrs: false,
      setup(_, { slots }) {
        const context = inject(contextKey)
        return () =>
          h('div', { onClick: () => context.setOpen(!context.open.value) }, slots.default?.())
      }
    },
    PopoverContent: {
      inheritAttrs: false,
      props: {
        class: { type: null, default: '' },
        align: { type: String, default: 'center' },
        sideOffset: { type: Number, default: 4 }
      },
      setup(props, { attrs, slots }) {
        const context = inject(contextKey)
        return () =>
          context.open.value
            ? h(
                Teleport,
                { to: 'body' },
                h(
                  'div',
                  { ...attrs, class: props.class, 'data-popover-content': '' },
                  slots.default?.()
                )
              )
            : null
      }
    }
  }
})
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
  '/inboxes/teams/:teamID',
  '/inboxes/views/:viewID',
  '/contacts',
  '/reports/overview',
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
const navButtons = () => [...(sectionNav()?.querySelectorAll('button.app-nav-item') ?? [])]
const navSubButtons = () => [...(sectionNav()?.querySelectorAll('button.app-nav-sub') ?? [])]
const popoverContents = () => [...document.querySelectorAll('[data-popover-content]')]
const popoverContent = (label) =>
  popoverContents().find((content) => content.getAttribute('aria-label') === label)
const normalizedText = (element) => element.textContent.replace(/\s+/g, '')

const unmountSidebar = () => {
  app?.unmount()
  root?.remove()
  app = null
  root = null
}

const mountSidebar = async (
  path,
  {
    collapsed = true,
    portal = false,
    teams = [],
    views = [],
    sharedViews = [],
    viewCounts = {},
    canManageViews = true
  } = {}
) => {
  mocks.sidebar.state = ref(collapsed ? 'collapsed' : 'expanded')
  mocks.portalStore.isContact = portal
  mocks.userStore.teams = teams
  mocks.viewStore.views = views
  mocks.sharedViewStore.sharedViewList = sharedViews
  mocks.userStore.can = (permission) => canManageViews && permission === 'view:manage'
  mocks.conversationStore.sidebarCounts = { views: viewCounts }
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

describe('PrimarySidebar section navigation', () => {
  it('keeps agent account links reachable as icons when collapsed', async () => {
    await mountSidebar('/account/profile')

    const aside = root.querySelector('aside')
    expect(aside.classList.contains('w-12')).toBe(true)
    expect(aside.classList.contains('w-[204px]')).toBe(false)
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

    const aside = root.querySelector('aside')
    expect(aside.classList.contains('w-[204px]')).toBe(true)
    expect(aside.classList.contains('w-12')).toBe(false)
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

  it('does not render the section nav on collapsed admin, contacts, or reports pages', async () => {
    for (const path of ['/admin/general', '/contacts', '/reports/overview']) {
      await mountSidebar(path)
      expect(sectionNav()).toBeNull()
      unmountSidebar()
    }
  })

  it('shows inbox group popover triggers when collapsed', async () => {
    await mountSidebar('/inboxes/all', {
      teams: [{ id: 1, name: 'Support', emoji: '💬' }],
      views: [{ id: 10, name: 'Open' }],
      sharedViews: [{ id: 20, name: 'Team shared' }]
    })

    const nav = sectionNav()
    expect(nav).not.toBeNull()
    const triggers = navButtons()
    expect(triggers).toHaveLength(3)
    expect(triggers.map((trigger) => trigger.getAttribute('aria-label'))).toEqual([
      'globals.terms.teamInbox:2',
      'globals.terms.view:2',
      'globals.terms.sharedView:2'
    ])
    expect(triggers.map((trigger) => trigger.getAttribute('title'))).toEqual([
      'globals.terms.teamInbox:2',
      'globals.terms.view:2',
      'globals.terms.sharedView:2'
    ])
    expect(triggers.map((trigger) => trigger.getAttribute('aria-haspopup'))).toEqual([
      'dialog',
      'dialog',
      'dialog'
    ])
    expect(triggers.map((trigger) => trigger.getAttribute('aria-expanded'))).toEqual([
      'false',
      'false',
      'false'
    ])
    for (const trigger of triggers) {
      expect(trigger.classList.contains('justify-center')).toBe(true)
      expect(trigger.classList.contains('px-0')).toBe(true)
      expect(trigger.textContent.trim()).toBe('')
    }
    expect(popoverContents()).toHaveLength(0)
  })

  it('opens collapsed inbox popovers and closes them on selection', async () => {
    await mountSidebar('/inboxes/all', {
      teams: [{ id: 1, name: 'Support', emoji: '💬' }],
      views: [{ id: 10, name: 'Open' }],
      sharedViews: [{ id: 20, name: 'Team shared' }],
      viewCounts: { 10: 5 }
    })
    const triggers = navButtons()

    triggers[0].click()
    await nextTick()
    expect(triggers[0].getAttribute('aria-expanded')).toBe('true')
    const teamPopover = popoverContent('globals.terms.teamInbox:2')
    expect(teamPopover).not.toBeNull()
    const teamItem = teamPopover.querySelector('button.app-nav-sub')
    expect(normalizedText(teamItem)).toBe('💬Support')
    teamItem.click()
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    expect(triggers[0].getAttribute('aria-expanded')).toBe('false')

    triggers[1].click()
    await nextTick()
    expect(triggers[1].getAttribute('aria-expanded')).toBe('true')
    const viewPopover = popoverContent('globals.terms.view:2')
    expect(viewPopover).not.toBeNull()
    const viewItem = viewPopover.querySelector('button.app-nav-sub')
    expect(normalizedText(viewItem)).toBe('Open5')
    const count = viewItem.querySelector('.app-nav-count')
    expect(count.textContent.trim()).toBe('5')
    expect(count.getAttribute('aria-label')).toBe('conversation.sidebarCounts.view:5')
    expect(viewPopover.querySelector('button[aria-label="command.newView"]')).not.toBeNull()
    expect(
      viewPopover.querySelector('button[aria-label="globals.messages.moreActions"]')
    ).not.toBeNull()
    expect(normalizedText(viewPopover)).toContain('globals.messages.edit')
    expect(normalizedText(viewPopover)).toContain('globals.messages.delete')
    viewItem.click()
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    expect(triggers[1].getAttribute('aria-expanded')).toBe('false')

    triggers[2].click()
    await nextTick()
    expect(triggers[2].getAttribute('aria-expanded')).toBe('true')
    const sharedPopover = popoverContent('globals.terms.sharedView:2')
    expect(sharedPopover).not.toBeNull()
    const sharedItem = sharedPopover.querySelector('button.app-nav-sub')
    expect(normalizedText(sharedItem)).toBe('Teamshared')
    sharedItem.click()
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    expect(triggers[2].getAttribute('aria-expanded')).toBe('false')
  })

  it('keeps the view group behind the VIEW_MANAGE permission when collapsed', async () => {
    const options = {
      teams: [{ id: 1, name: 'Support' }],
      sharedViews: [{ id: 20, name: 'Team shared' }]
    }

    await mountSidebar('/inboxes/all', { ...options, canManageViews: false })
    expect(navButtons().map((trigger) => trigger.getAttribute('aria-label'))).toEqual([
      'globals.terms.teamInbox:2',
      'globals.terms.sharedView:2'
    ])
    unmountSidebar()

    await mountSidebar('/inboxes/all', { ...options, canManageViews: true })
    expect(navButtons().map((trigger) => trigger.getAttribute('aria-label'))).toEqual([
      'globals.terms.teamInbox:2',
      'globals.terms.view:2',
      'globals.terms.sharedView:2'
    ])
  })

  it('shows the view trigger and create action when no views exist', async () => {
    await mountSidebar('/inboxes/all')

    const triggers = navButtons()
    expect(triggers.map((trigger) => trigger.getAttribute('aria-label'))).toEqual([
      'globals.terms.view:2'
    ])
    triggers[0].click()
    await nextTick()
    const viewPopover = popoverContent('globals.terms.view:2')
    expect(viewPopover).not.toBeNull()
    expect(viewPopover.querySelector('button[aria-label="command.newView"]')).not.toBeNull()
    expect(viewPopover.querySelectorAll('button.app-nav-sub')).toHaveLength(0)
  })

  it('closes collapsed inbox popovers when the sidebar expands or the route changes', async () => {
    await mountSidebar('/inboxes/all', {
      teams: [{ id: 1, name: 'Support' }],
      views: [{ id: 10, name: 'Open' }],
      sharedViews: [{ id: 20, name: 'Team shared' }]
    })
    const openTeamPopover = async () => {
      navButtons()[0].click()
      await nextTick()
      expect(popoverContent('globals.terms.teamInbox:2')).not.toBeNull()
    }

    await openTeamPopover()
    mocks.sidebar.state.value = 'expanded'
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    mocks.sidebar.state.value = 'collapsed'
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    expect(navButtons()[0].getAttribute('aria-expanded')).toBe('false')

    await openTeamPopover()
    await router.push('/account/profile')
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    await router.push('/inboxes/all')
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    expect(navButtons()[0].getAttribute('aria-expanded')).toBe('false')

    await openTeamPopover()
    await router.push('/inboxes/teams/1')
    await nextTick()
    expect(popoverContents()).toHaveLength(0)
    expect(navButtons()[0].getAttribute('aria-expanded')).toBe('false')
  })

  it('does not render the section nav when collapsed inbox has no groups', async () => {
    await mountSidebar('/inboxes/all', { canManageViews: false })
    expect(sectionNav()).toBeNull()
  })

  it('marks the collapsed inbox group that owns the current route', async () => {
    const options = {
      teams: [{ id: 1, name: 'Support' }],
      views: [{ id: 10, name: 'Open' }],
      sharedViews: [{ id: 20, name: 'Team shared' }]
    }

    await mountSidebar('/inboxes/teams/1', options)
    expect(navButtons().map((trigger) => trigger.getAttribute('aria-current'))).toEqual([
      'page',
      null,
      null
    ])
    unmountSidebar()

    await mountSidebar('/inboxes/views/10', options)
    expect(navButtons().map((trigger) => trigger.getAttribute('aria-current'))).toEqual([
      null,
      'page',
      null
    ])
    unmountSidebar()

    await mountSidebar('/inboxes/views/20', options)
    expect(navButtons().map((trigger) => trigger.getAttribute('aria-current'))).toEqual([
      null,
      null,
      'page'
    ])
  })

  it('keeps the expanded inbox group structure', async () => {
    await mountSidebar('/inboxes/all', {
      collapsed: false,
      teams: [{ id: 1, name: 'Support' }],
      views: [{ id: 10, name: 'Open' }],
      sharedViews: [{ id: 20, name: 'Team shared' }],
      viewCounts: { 10: 5 }
    })

    expect(sectionNav()).not.toBeNull()
    expect(navButtons().map(normalizedText)).toEqual([
      'globals.terms.teamInbox:2',
      'globals.terms.view:2',
      'globals.terms.sharedView:2'
    ])
    expect(navSubButtons().map(normalizedText)).toEqual(['Support', 'Open5', 'Teamshared'])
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
