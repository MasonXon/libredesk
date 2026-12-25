// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'

const containerWidth = ref(800)
const compactViewport = ref(false)

vi.mock('@vueuse/core', async (importOriginal) => ({
  ...await importOriginal(),
  useElementSize: () => ({ width: containerWidth, height: ref(600) }),
  useMediaQuery: () => compactViewport,
  useStorage: (_key, initial) => ref(initial)
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key) => key }) }))
vi.mock('@shared-ui/composables', async (importOriginal) => ({
  ...(await importOriginal()),
  useIsMobile: () => ref(false)
}))
vi.mock('@shared-ui/components/ui/button', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      setup: (_, { attrs, slots }) => () => h('button', attrs, slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/error', async () => {
  const { h } = await import('vue')
  return {
    Error: {
      props: ['errorMessage'],
      setup: (props) => () => h('div', { class: 'error' }, props.errorMessage)
    }
  }
})
vi.mock('@shared-ui/components/ui/spinner', async () => {
  const { h } = await import('vue')
  return { Spinner: { setup: () => () => h('div', { class: 'spinner' }) } }
})
vi.mock('@shared-ui/components/ui/sheet', async () => {
  const { h } = await import('vue')
  const slot = { setup: (_, { slots }) => () => h('div', slots.default?.()) }
  return { Sheet: slot, SheetContent: slot, SheetTitle: slot }
})
vi.mock('@shared-ui/components/ui/resizable', async () => {
  const { h } = await import('vue')
  const slot = { setup: (_, { slots }) => () => h('div', slots.default?.()) }
  return { ResizablePanelGroup: slot, ResizablePanel: slot, ResizableHandle: slot }
})
vi.mock('@main/features/portal/PortalMessageBubble.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['message'],
      setup: (props) => () =>
        h('div', { class: 'portal-message', 'data-id': props.message.id }, props.message.text || '')
    }
  }
})
vi.mock('@main/features/portal/PortalReplyBox.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['number'],
      emits: ['sent'],
      setup: (_, { emit }) => () =>
        h('button', { class: 'reply-sent', onClick: () => emit('sent') })
    }
  }
})
vi.mock('@main/features/portal/PortalTicketSidebar.vue', async () => {
  const { h } = await import('vue')
  return { default: { setup: () => () => h('div', { class: 'portal-sidebar' }) } }
})

const { getPortalTicket, getPortalTickets, subscribePortalTicket, unsubscribePortalTicket } =
  vi.hoisted(() => ({
    getPortalTicket: vi.fn(),
    getPortalTickets: vi.fn(),
    subscribePortalTicket: vi.fn(),
    unsubscribePortalTicket: vi.fn()
  }))

vi.mock('@main/api', () => ({ default: { getPortalTicket, getPortalTickets } }))
vi.mock('@main/portalWebSocket.js', () => ({ subscribePortalTicket, unsubscribePortalTicket }))

import PortalTicketDetailView from './PortalTicketDetailView.vue'
import { usePortalTicketsStore } from '@main/stores/portalTickets'

let app
let host
let router
let detailNumber

const ticketPage = (overrides = {}) => ({
  reference_number: '123',
  subject: 'Ticket subject',
  status_class: 'open',
  status_key: 'open',
  status_label: 'Open',
  page: 1,
  total_pages: 1,
  messages: [],
  ...overrides
})

const settle = async () => {
  for (let i = 0; i < 10; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

const mountDetail = async (number = '123') => {
  const pinia = createPinia()
  setActivePinia(pinia)
  const store = usePortalTicketsStore()
  detailNumber = ref(number)
  subscribePortalTicket.mockImplementation((ticketNumber) => store.setActiveTicket(ticketNumber))
  unsubscribePortalTicket.mockImplementation((ticketNumber) => store.clearActiveTicket(ticketNumber))
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { name: 'portal-tickets', path: '/portal/tickets', component: { template: '<div />' } },
      { name: 'portal-ticket', path: '/portal/tickets/:number', component: { template: '<div />' } }
    ]
  })
  await router.push({ name: 'portal-ticket', params: { number } })
  await router.isReady()
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({
    setup: () => () => h(PortalTicketDetailView, { number: detailNumber.value })
  })
  app.use(pinia)
  app.use(router)
  app.mount(host)
  await settle()
  return store
}

const unmountDetail = () => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
}

const messageIds = () => [...host.querySelectorAll('.portal-message')].map((el) => el.dataset.id)

beforeEach(() => {
  vi.clearAllMocks()
  vi.stubGlobal('requestAnimationFrame', (callback) => {
    callback()
    return 0
  })
  getPortalTickets.mockResolvedValue({
    data: { data: { tickets: [], total: 0, page: 1, total_pages: 1 } }
  })
})

afterEach(() => {
  unmountDetail()
  vi.unstubAllGlobals()
})

describe('PortalTicketDetailView push updates', () => {
  it('activates and subscribes on mount, then unsubscribes on unmount', async () => {
    getPortalTicket.mockResolvedValue({
      data: { data: ticketPage({ messages: [{ id: 2, text: 'hello' }] }) }
    })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    expect(getPortalTicket).toHaveBeenCalledExactlyOnceWith('123')
    expect(store.activeTicketNumber).toBe('123')
    expect(subscribePortalTicket).toHaveBeenCalledExactlyOnceWith('123')

    unmountDetail()
    expect(unsubscribePortalTicket).toHaveBeenCalledExactlyOnceWith('123')
    expect(store.activeTicketNumber).toBe('')
  })

  it('merges pushed updates without dropping earlier loaded messages', async () => {
    const firstPage = ticketPage({
      page: 1,
      total_pages: 2,
      messages: [{ id: 2, text: 'current' }]
    })
    const earlierPage = ticketPage({
      page: 2,
      total_pages: 2,
      messages: [{ id: 1, text: 'older' }]
    })
    const refreshedPage = ticketPage({
      page: 1,
      total_pages: 2,
      subject: 'Updated subject',
      messages: [
        { id: 2, text: 'current' },
        { id: 3, text: 'new reply' }
      ]
    })
    let latestCalls = 0
    getPortalTicket.mockImplementation((_number, options) => {
      if (options?.page === 2) return Promise.resolve({ data: { data: earlierPage } })
      latestCalls++
      return Promise.resolve({ data: { data: latestCalls === 1 ? firstPage : refreshedPage } })
    })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    const loadEarlier = [...host.querySelectorAll('button')].find((button) =>
      button.textContent.includes('portal.loadEarlierMessages')
    )
    expect(loadEarlier).toBeDefined()
    loadEarlier.click()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(2))
    expect(messageIds()).toEqual(['1', '2'])

    store.handlePortalMessage({
      type: 'portal_ticket_event',
      data: { reference_number: '123', kind: 'message' }
    })

    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(3), {
      timeout: 2000
    })
    expect(messageIds()).toEqual(['1', '2', '3'])
    expect(host.querySelectorAll('.portal-message')[2].textContent).toBe('new reply')
    expect(getPortalTicket).toHaveBeenLastCalledWith('123')
  })

  it('scrolls to the newest message when a pushed update adds one', async () => {
    getPortalTicket
      .mockResolvedValueOnce({
        data: { data: ticketPage({ messages: [{ id: 1, text: 'older' }] }) }
      })
      .mockResolvedValueOnce({
        data: {
          data: ticketPage({
            messages: [
              { id: 1, text: 'older' },
              { id: 2, text: 'new reply' }
            ]
          })
        }
      })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    const scroller = host.querySelector('[data-testid="portal-messages"]')
    Object.defineProperty(scroller, 'scrollHeight', { configurable: true, value: 640 })
    Object.defineProperty(scroller, 'clientHeight', { configurable: true, value: 240 })

    store.handlePortalMessage({
      type: 'portal_ticket_event',
      data: { reference_number: '123', kind: 'message' }
    })

    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(2), {
      timeout: 2000
    })
    await vi.waitFor(() => expect(scroller.scrollTop).toBe(640))
  })

  it('shows the unread count while scrolled up and jumps to bottom on click', async () => {
    getPortalTicket
      .mockResolvedValueOnce({
        data: { data: ticketPage({ messages: [{ id: 1, text: 'older', is_agent: true }] }) }
      })
      .mockResolvedValueOnce({
        data: {
          data: ticketPage({
            messages: [
              { id: 1, text: 'older', is_agent: true },
              { id: 2, text: 'new reply', is_agent: true }
            ]
          })
        }
      })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    const scroller = host.querySelector('[data-testid="portal-messages"]')
    Object.defineProperty(scroller, 'scrollHeight', { configurable: true, value: 640 })
    Object.defineProperty(scroller, 'clientHeight', { configurable: true, value: 240 })

    scroller.scrollTop = 600
    scroller.dispatchEvent(new Event('scroll'))
    scroller.scrollTop = 100
    scroller.dispatchEvent(new Event('scroll'))
    await nextTick()

    const button = host.querySelector('button[aria-label="globals.messages.scrollToLatest"]')
    expect(button).not.toBeNull()
    expect(button.parentElement.style.display).not.toBe('none')

    store.handlePortalMessage({
      type: 'portal_ticket_event',
      data: { reference_number: '123', kind: 'message' }
    })

    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(2), {
      timeout: 2000
    })
    await vi.waitFor(() => expect(button.parentElement.textContent).toContain('1'))
    expect(scroller.scrollTop).toBe(100)

    button.click()
    await nextTick()
    expect(scroller.scrollTop).toBe(640)
    expect(button.parentElement.textContent.trim()).toBe('')
    await nextTick()
    expect(button.parentElement.style.display).toBe('none')
  })

  it('returns to the list when the open ticket is deleted', async () => {
    getPortalTicket.mockResolvedValue({
      data: { data: ticketPage({ messages: [{ id: 1, text: 'hello' }] }) }
    })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    store.handlePortalMessage({
      type: 'portal_ticket_event',
      data: { reference_number: '123', kind: 'delete' }
    })

    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('portal-tickets'))
    expect(getPortalTickets).toHaveBeenCalled()
  })

  it('returns to the list when a pushed refresh reports the ticket is gone', async () => {
    getPortalTicket
      .mockResolvedValueOnce({ data: { data: ticketPage({ messages: [{ id: 1, text: 'hello' }] }) } })
      .mockRejectedValueOnce({ response: { status: 404 } })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    store.handlePortalMessage({
      type: 'portal_ticket_event',
      data: { reference_number: '123', kind: 'update' }
    })

    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('portal-tickets'), {
      timeout: 2000
    })
    expect(getPortalTickets).toHaveBeenCalled()
  })

  it('clears a stale load error after a pushed refresh succeeds', async () => {
    getPortalTicket
      .mockRejectedValueOnce({ response: { status: 500, data: { message: 'Load failed' } } })
      .mockResolvedValueOnce({
        data: { data: ticketPage({ messages: [{ id: 1, text: 'recovered' }] }) }
      })

    const store = await mountDetail()
    await vi.waitFor(() => expect(host.querySelector('.error')?.textContent).toBe('Load failed'))

    store.handlePortalMessage({
      type: 'portal_ticket_event',
      data: { reference_number: '123', kind: 'message' }
    })

    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1), {
      timeout: 2000
    })
    expect(host.querySelector('.error')).toBeNull()
  })

  it('clears the previous ticket before loading a different number', async () => {
    let rejectSecond
    getPortalTicket
      .mockResolvedValueOnce({
        data: { data: ticketPage({ reference_number: '123', messages: [{ id: 1, text: 'old' }] }) }
      })
      .mockImplementationOnce(() => new Promise((_, reject) => {
        rejectSecond = reject
      }))

    await mountDetail('123')
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    detailNumber.value = '456'
    await nextTick()

    expect(host.querySelectorAll('.portal-message')).toHaveLength(0)
    expect(host.querySelector('.spinner')).not.toBeNull()
    expect(unsubscribePortalTicket).toHaveBeenCalledWith('123')
    expect(subscribePortalTicket).toHaveBeenCalledWith('456')

    rejectSecond({ response: { status: 500, data: { message: 'Load failed' } } })
    await vi.waitFor(() => expect(host.querySelector('.error')?.textContent).toBe('Load failed'))
    expect(host.querySelectorAll('.portal-message')).toHaveLength(0)
  })

  it('refreshes the ticket and list after sending a reply', async () => {
    getPortalTicket
      .mockResolvedValueOnce({
        data: { data: ticketPage({ messages: [{ id: 1, text: 'first' }] }) }
      })
      .mockResolvedValueOnce({
        data: {
          data: ticketPage({
            messages: [
              { id: 1, text: 'first' },
              { id: 2, text: 'mine' }
            ]
          })
        }
      })

    await mountDetail()
    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(1))

    host.querySelector('.reply-sent').click()

    await vi.waitFor(() => expect(host.querySelectorAll('.portal-message')).toHaveLength(2))
    expect(getPortalTickets).toHaveBeenCalled()
  })
})
