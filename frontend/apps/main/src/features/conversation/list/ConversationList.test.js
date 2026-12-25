// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { permissions as perms } from '@main/constants/permissions'

const mocks = vi.hoisted(() => ({
  conversationStore: {
    conversationsList: [],
    conversations: {
      loading: false,
      fetching: false,
      errorMessage: '',
      hasMore: false,
      sortField: 'newest'
    },
    selectedCount: 0,
    statuses: [],
    statusOptions: [],
    getListStatus: '',
    getContactFullName: () => '',
    isConversationOpen: false,
    setListStatus: vi.fn(),
    resetConversations: vi.fn(),
    fetchConversationsList: vi.fn(),
    fetchNextConversations: vi.fn()
  },
  teamStore: { ensureTeamIDs: vi.fn() },
  userStore: { can: vi.fn(() => true) }
}))

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key) => key }) }))
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: { template: '<button><slot /></button>' }
}))
vi.mock('@shared-ui/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuRadioGroup: { template: '<div><slot /></div>' },
  DropdownMenuRadioItem: { template: '<div><slot /></div>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' }
}))
vi.mock('@/stores/conversation', () => ({
  useConversationStore: () => mocks.conversationStore
}))
vi.mock('@main/stores/user', () => ({ useUserStore: () => mocks.userStore }))
vi.mock('@/stores/team', () => ({ useTeamStore: () => mocks.teamStore }))
vi.mock('@/composables/useBulkActionPermissions', () => ({
  useBulkActionPermissions: () => ({ canBulkAct: false })
}))
vi.mock('@/features/conversation/list/ConversationEmptyList.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@/features/conversation/list/ConversationBulkActionToolbar.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@/features/conversation/list/ConversationListItem.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@/features/conversation/list/ConversationListItemSkeleton.vue', () => ({
  default: { template: '<div />' }
}))

import ConversationList from './ConversationList.vue'

// Mirrors the inbox, view, and team routes in frontend/apps/main/src/router/index.js;
// keep route names and nesting in sync with the production router.
const routes = [
  {
    path: '/inboxes/teams/:teamID',
    name: 'teams',
    component: { template: '<div />' },
    children: [
      { path: '', name: 'team-inbox', component: { template: '<div />' } },
      {
        path: 'conversation/:uuid',
        name: 'team-inbox-conversation',
        component: { template: '<div />' }
      }
    ]
  },
  {
    path: '/inboxes/views/:viewID',
    name: 'views',
    component: { template: '<div />' },
    children: [
      { path: '', name: 'view-inbox', component: { template: '<div />' } },
      {
        path: 'conversation/:uuid',
        name: 'view-inbox-conversation',
        component: { template: '<div />' }
      }
    ]
  },
  {
    path: '/inboxes/:type(assigned|unassigned|all|mentioned)?',
    name: 'inboxes',
    component: { template: '<div />' },
    children: [
      { path: '', name: 'inbox', component: { template: '<div />' } },
      {
        path: 'conversation/:uuid',
        name: 'inbox-conversation',
        component: { template: '<div />' }
      }
    ]
  }
]

let app
let root

const mountList = async (path) => {
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()

  root = document.createElement('div')
  document.body.append(root)
  app = createApp({ render: () => h(ConversationList) })
  app.use(router)
  app.config.globalProperties.$t = (key) => key
  app.mount(root)
  await nextTick()
  return router
}

const chips = () => [...root.querySelectorAll('button[aria-pressed]')]

beforeEach(() => {
  mocks.userStore.can.mockImplementation(() => true)
})

afterEach(() => {
  app?.unmount()
  root?.remove()
  app = null
  root = null
  vi.clearAllMocks()
})

describe('ConversationList inbox chips', () => {
  it.each(['/inboxes/views/7', '/inboxes/views/7/conversation/abc'])(
    'navigates to all conversations and highlights the all chip from the custom view route %s',
    async (path) => {
      const router = await mountList(path)

      expect(chips().map((chip) => chip.textContent.trim())).toEqual([
        'conversation.myInbox',
        'conversation.mentions',
        'globals.terms.unassigned',
        'globals.messages.all'
      ])
      expect(chips().map((chip) => chip.getAttribute('aria-pressed'))).toEqual([
        'false',
        'false',
        'false',
        'false'
      ])

      chips().at(-1).click()
      await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/inboxes/all'))
      await nextTick()

      expect(root.querySelector('.conv-list').className).not.toContain('chip-swipe')
      expect(chips().map((chip) => chip.getAttribute('aria-pressed'))).toEqual([
        'false',
        'false',
        'false',
        'true'
      ])
    }
  )

  it.each([
    [
      perms.CONVERSATIONS_READ_UNASSIGNED,
      ['conversation.myInbox', 'conversation.mentions', 'globals.messages.all']
    ],
    [
      perms.CONVERSATIONS_READ_ALL,
      ['conversation.myInbox', 'conversation.mentions', 'globals.terms.unassigned']
    ]
  ])('trims inbox chips on a custom view without %s', async (permission, expectedLabels) => {
    mocks.userStore.can.mockImplementation((granted) => granted !== permission)

    await mountList('/inboxes/views/7')

    expect(chips().map((chip) => chip.textContent.trim())).toEqual(expectedLabels)
  })

  it.each(['/inboxes/teams/5', '/inboxes/teams/5/conversation/abc'])(
    'does not show inbox chips on the team route %s',
    async (path) => {
      await mountList(path)

      expect(chips()).toEqual([])
    }
  )

  it('keeps the current inbox chip highlighted on inbox routes', async () => {
    await mountList('/inboxes/assigned')

    expect(chips().map((chip) => chip.getAttribute('aria-pressed'))).toEqual([
      'true',
      'false',
      'false',
      'false'
    ])
  })
})
