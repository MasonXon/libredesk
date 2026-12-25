// @vitest-environment jsdom
import { createApp, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App.vue'

const spies = vi.hoisted(() => ({
  emitterOn: vi.fn(),
  initWS: vi.fn(),
  initPortalWS: vi.fn(),
  closePortalWS: vi.fn(),
  isContact: false,
  getCurrentUser: vi.fn().mockResolvedValue({}),
  fetchConfig: vi.fn().mockResolvedValue(null),
  fetchSidebarCounts: vi.fn(),
  fetchViews: vi.fn().mockResolvedValue({}),
  loadSharedViews: vi.fn().mockResolvedValue({}),
  fetchStatuses: vi.fn().mockResolvedValue({}),
  fetchPriorities: vi.fn().mockResolvedValue({}),
  fetchAllDrafts: vi.fn().mockResolvedValue({}),
  fetchUsers: vi.fn().mockResolvedValue({}),
  fetchTeams: vi.fn().mockResolvedValue({}),
  fetchInboxes: vi.fn().mockResolvedValue({}),
  fetchSlas: vi.fn().mockResolvedValue({}),
  fetchTags: vi.fn().mockResolvedValue({}),
  fetchCustomAttributes: vi.fn().mockResolvedValue({}),
  fetchPrompts: vi.fn().mockResolvedValue({}),
  refreshPush: vi.fn().mockResolvedValue({})
}))

vi.mock('./websocket.js', () => ({ initWS: spies.initWS }))
vi.mock('./portalWebSocket.js', () => ({
  initPortalWS: spies.initPortalWS,
  closePortalWS: spies.closePortalWS
}))
vi.mock('./composables/useIdleDetection', () => ({ useIdleDetection: vi.fn() }))
vi.mock('./composables/useEmitter', () => ({ useEmitter: () => ({ on: spies.emitterOn }) }))
vi.mock('./composables/useKeyboardShortcutsDialog', async () => {
  const { ref } = await import('vue')
  return { useKeyboardShortcutsDialog: () => ({ open: ref(false) }) }
})
vi.mock('@shared-ui/composables/useNotificationSound', () => ({ initAudioContext: vi.fn() }))
vi.mock('@/features/conversation/useNewConversationDraft.js', () => ({ hasNewConversationDraft: () => false }))
vi.mock('@/composables/usePushNotifications', () => ({
  usePushNotifications: () => ({ refresh: spies.refreshPush })
}))
vi.mock('@main/api', () => ({
  default: {
    getNotificationPreferences: vi.fn().mockResolvedValue({
      data: { data: { vapid_public_key: '', push_endpoints: [] } }
    })
  }
}))
vi.mock('@main/layouts/AppShell.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/features/command/CommandBox.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/features/conversation/CreateConversation.vue', () => ({ default: { template: '<div />' } }))
vi.mock('./components/KeyboardShortcutsDialog.vue', () => ({ default: { template: '<div />' } }))

vi.mock('./stores/user', () => ({
  useUserStore: () => ({ userID: 1, getCurrentUser: spies.getCurrentUser })
}))
vi.mock('./stores/portal', () => ({
  usePortalStore: () => ({
    get isContact () { return spies.isContact },
    fetchConfig: spies.fetchConfig
  })
}))
vi.mock('./stores/conversation', () => ({
  useConversationStore: () => ({
    fetchSidebarCounts: spies.fetchSidebarCounts,
    fetchStatuses: spies.fetchStatuses,
    fetchPriorities: spies.fetchPriorities,
    fetchAllDrafts: spies.fetchAllDrafts
  })
}))
vi.mock('./stores/inbox', () => ({ useInboxStore: () => ({ fetchInboxes: spies.fetchInboxes }) }))
vi.mock('./stores/users', () => ({ useUsersStore: () => ({ fetchUsers: spies.fetchUsers }) }))
vi.mock('./stores/team', () => ({ useTeamStore: () => ({ fetchTeams: spies.fetchTeams }) }))
vi.mock('./stores/sla', () => ({ useSlaStore: () => ({ fetchSlas: spies.fetchSlas }) }))
vi.mock('./stores/sharedView', () => ({ useSharedViewStore: () => ({ loadSharedViews: spies.loadSharedViews }) }))
vi.mock('./stores/tag', () => ({ useTagStore: () => ({ fetchTags: spies.fetchTags }) }))
vi.mock('./stores/customAttributes', () => ({
  useCustomAttributeStore: () => ({ fetchCustomAttributes: spies.fetchCustomAttributes })
}))
vi.mock('./stores/notification', () => ({ useNotificationStore: () => ({ unreadCount: 0 }) }))
vi.mock('@main/stores/aiPrompt', () => ({ useAiPromptStore: () => ({ fetchPrompts: spies.fetchPrompts }) }))
vi.mock('./stores/view', () => ({ useViewStore: () => ({ fetchViews: spies.fetchViews }) }))

const routes = ['/account/profile', '/inboxes/all', '/inboxes/assigned', '/inboxes/teams/:teamID']
  .map(path => ({ path, component: { template: '<div />' } }))
routes.push({ path: '/portal/tickets', component: { template: '<div />' } })

let app
let host
let router

const conversationOpens = () => spies.emitterOn.mock.calls.filter(([event]) => event === 'open-create-conversation')

const mountApp = async (path) => {
  setActivePinia(createPinia())
  router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()

  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp(App)
  app.use(router)
  app.mount(host)
  await nextTick()
}

beforeEach(() => {
  vi.clearAllMocks()
  spies.isContact = false
  localStorage.clear()
})

afterEach(() => {
  app?.unmount()
  host?.remove()
})

describe('app store initialization', () => {
  it('initializes once after leaving the setup page', async () => {
    await mountApp('/account/profile?setup2fa=1')

    expect(spies.getCurrentUser).toHaveBeenCalledTimes(1)
    expect(spies.fetchViews).not.toHaveBeenCalled()
    expect(conversationOpens()).toHaveLength(0)

    await router.push('/inboxes/all')

    await vi.waitFor(() => expect(spies.fetchViews).toHaveBeenCalledTimes(1))
    expect(conversationOpens()).toHaveLength(1)
    expect(conversationOpens()[0][1]).toEqual(expect.any(Function))
    expect(spies.getCurrentUser).toHaveBeenCalledTimes(1)
  })

  it('does not initialize again after revisiting the setup page', async () => {
    await mountApp('/inboxes/all')
    await vi.waitFor(() => expect(spies.fetchViews).toHaveBeenCalledTimes(1))

    await router.push('/account/profile?setup2fa=1')
    await router.push('/inboxes/all')

    expect(spies.fetchViews).toHaveBeenCalledTimes(1)
    expect(conversationOpens()).toHaveLength(1)
  })

  it('keeps the last primary inbox path while browsing a team inbox', async () => {
    await mountApp('/inboxes/assigned')
    expect(localStorage.getItem('lastInboxPath')).toBe('/inboxes/assigned')

    await router.push('/inboxes/teams/42')
    await nextTick()

    expect(localStorage.getItem('lastInboxPath')).toBe('/inboxes/assigned')
  })

  it('connects the portal websocket only for contacts', async () => {
    spies.isContact = true
    await mountApp('/portal/tickets')

    expect(spies.initPortalWS).toHaveBeenCalledOnce()
    expect(spies.initWS).not.toHaveBeenCalled()
    expect(spies.fetchConfig).toHaveBeenCalledOnce()

    app.unmount()
    expect(spies.closePortalWS).toHaveBeenCalledOnce()
    app = undefined
    host.remove()
    host = undefined
  })

  it('closes the portal websocket on logout after the contact session is cleared', async () => {
    spies.isContact = true
    await mountApp('/portal/tickets')
    expect(spies.initPortalWS).toHaveBeenCalledOnce()

    spies.isContact = false
    app.unmount()
    host.remove()

    expect(spies.closePortalWS).toHaveBeenCalledOnce()
    expect(spies.initWS).not.toHaveBeenCalled()
    app = undefined
    host = undefined
  })
})
