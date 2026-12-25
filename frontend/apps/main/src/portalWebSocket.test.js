// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const portalTickets = vi.hoisted(() => {
  const store = {
    activeTicketNumber: '',
    handlePortalMessage: vi.fn(),
    resync: vi.fn(),
    setActiveTicket: vi.fn((number) => {
      store.activeTicketNumber = String(number)
    }),
    clearActiveTicket: vi.fn((number) => {
      if (String(store.activeTicketNumber) === String(number)) store.activeTicketNumber = ''
    })
  }
  return store
})

vi.mock('./stores/portalTickets', () => ({ usePortalTicketsStore: () => portalTickets }))

import {
  PortalWebSocketClient,
  closePortalWS,
  initPortalWS,
  subscribePortalTicket,
  unsubscribePortalTicket
} from './portalWebSocket'

let sockets
let windowListeners
let documentListeners

class FakeSocket {
  static CONNECTING = 0
  static OPEN = 1

  constructor(url) {
    this.url = url
    this.readyState = FakeSocket.CONNECTING
    this.listeners = {}
    this.sent = []
    this.closed = false
    sockets.push(this)
  }

  addEventListener(type, handler) {
    this.listeners[type] = handler
  }

  send(payload) {
    this.sent.push(payload)
  }

  close() {
    this.closed = true
  }

  emit(type, event = {}) {
    if (type === 'open') this.readyState = FakeSocket.OPEN
    this.listeners[type]?.({ target: this, ...event })
  }
}

const decodeSent = (socket, index = 0) => JSON.parse(socket.sent[index])

beforeEach(() => {
  sockets = []
  windowListeners = {}
  documentListeners = {}
  portalTickets.activeTicketNumber = ''
  vi.useFakeTimers()
  vi.clearAllMocks()
  vi.stubGlobal('WebSocket', FakeSocket)
  vi.spyOn(window, 'addEventListener').mockImplementation((type, listener) => {
    windowListeners[type] = listener
  })
  vi.spyOn(window, 'removeEventListener').mockImplementation((type) => {
    delete windowListeners[type]
  })
  vi.spyOn(document, 'addEventListener').mockImplementation((type, listener) => {
    documentListeners[type] = listener
  })
  vi.spyOn(document, 'removeEventListener').mockImplementation((type) => {
    delete documentListeners[type]
  })
  Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
})

afterEach(() => {
  closePortalWS()
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('portal websocket connection', () => {
  it('connects to /portal/ws and subscribes to the active ticket on open', () => {
    portalTickets.activeTicketNumber = '123'
    const client = initPortalWS()
    expect(sockets).toHaveLength(1)
    expect(sockets[0].url).toBe('/portal/ws')

    sockets[0].emit('open')

    expect(client.socket).toBe(sockets[0])
    expect(decodeSent(sockets[0])).toEqual({
      type: 'portal_ticket_subscribe',
      data: { reference_number: '123' }
    })
  })

  it('sends ping heartbeats, records pong and closes stale sockets', () => {
    const client = initPortalWS()
    const socket = sockets[0]
    socket.emit('open')

    vi.advanceTimersByTime(30000)
    expect(socket.sent).toEqual(['ping'])
    const lastPong = client.lastPong
    vi.advanceTimersByTime(1000)
    socket.emit('message', { data: 'pong' })
    expect(client.lastPong).toBeGreaterThan(lastPong)

    client.lastPong -= 91000
    vi.advanceTimersByTime(30000)
    expect(socket.closed).toBe(true)
  })

  it('dispatches portal events and ignores errors, unknown types and invalid JSON', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    initPortalWS()
    const socket = sockets[0]
    socket.emit('open')

    const ticketEvent = { type: 'portal_ticket_event', data: { reference_number: '123', kind: 'message' } }
    const listEvent = { type: 'portal_list_event', data: { reference_number: '123', kind: 'update' } }
    socket.emit('message', { data: JSON.stringify(ticketEvent) })
    socket.emit('message', { data: JSON.stringify(listEvent) })
    socket.emit('message', { data: JSON.stringify({ type: 'error', data: 'nope' }) })
    socket.emit('message', { data: '{' })
    socket.emit('message', { data: JSON.stringify({ type: 'unknown', data: {} }) })
    socket.emit('message', { data: 'pong' })

    expect(portalTickets.handlePortalMessage).toHaveBeenNthCalledWith(1, ticketEvent)
    expect(portalTickets.handlePortalMessage).toHaveBeenNthCalledWith(2, listEvent)
    expect(portalTickets.handlePortalMessage).toHaveBeenCalledTimes(2)
    expect(warn).toHaveBeenCalledExactlyOnceWith('Portal WebSocket error:', 'nope')
  })

  it('reconnects and resyncs the active ticket after reopening', () => {
    portalTickets.activeTicketNumber = '123'
    const client = initPortalWS()
    sockets[0].emit('open')
    sockets[0].emit('close')

    expect(client.reconnectAttempts).toBe(1)
    vi.advanceTimersByTime(1000)
    expect(sockets).toHaveLength(2)
    sockets[1].emit('open')

    expect(portalTickets.resync).toHaveBeenCalledOnce()
    expect(decodeSent(sockets[1])).toEqual({
      type: 'portal_ticket_subscribe',
      data: { reference_number: '123' }
    })
  })

  it('backs off consecutive reconnect attempts', () => {
    initPortalWS()
    sockets[0].emit('close')
    vi.advanceTimersByTime(1000)
    expect(sockets).toHaveLength(2)

    sockets[1].emit('close')
    vi.advanceTimersByTime(1499)
    expect(sockets).toHaveLength(2)
    vi.advanceTimersByTime(1)
    expect(sockets).toHaveLength(3)
  })

  it('resyncs an open socket when focus, online or visibility returns', () => {
    initPortalWS()
    sockets[0].emit('open')

    windowListeners.focus()
    windowListeners.online()
    documentListeners.visibilitychange()

    expect(portalTickets.resync).toHaveBeenCalledTimes(3)
    expect(sockets).toHaveLength(1)
  })

  it('reconnects a non-open socket when the page becomes active again', () => {
    initPortalWS()
    expect(sockets).toHaveLength(1)

    windowListeners.focus()
    expect(sockets).toHaveLength(1)
    vi.advanceTimersByTime(1000)
    expect(sockets).toHaveLength(2)
  })

  it('stops reconnecting and removes listeners after close', () => {
    initPortalWS()
    const socket = sockets[0]
    socket.emit('open')

    closePortalWS()

    expect(socket.closed).toBe(true)
    expect(windowListeners).toEqual({})
    expect(documentListeners).toEqual({})
    socket.emit('close')
    vi.advanceTimersByTime(60000)
    expect(sockets).toHaveLength(1)
  })

  it('creates a fresh client and socket after close and re-login', () => {
    portalTickets.activeTicketNumber = '123'
    const firstClient = initPortalWS()
    const firstSocket = sockets[0]
    firstSocket.emit('open')

    closePortalWS()
    expect(firstSocket.closed).toBe(true)

    const secondClient = initPortalWS()
    expect(secondClient).not.toBe(firstClient)
    expect(sockets).toHaveLength(2)
    expect(sockets[1].url).toBe('/portal/ws')

    sockets[1].emit('open')
    expect(decodeSent(sockets[1])).toEqual({
      type: 'portal_ticket_subscribe',
      data: { reference_number: '123' }
    })
  })

  it('subscribes and unsubscribes the active ticket through the open socket', () => {
    initPortalWS()
    const socket = sockets[0]
    socket.emit('open')

    subscribePortalTicket('42')
    expect(portalTickets.setActiveTicket).toHaveBeenCalledWith('42')
    expect(decodeSent(socket, 0)).toEqual({
      type: 'portal_ticket_subscribe',
      data: { reference_number: '42' }
    })

    unsubscribePortalTicket('42')
    expect(portalTickets.clearActiveTicket).toHaveBeenCalledWith('42')
    expect(decodeSent(socket, 1)).toEqual({
      type: 'portal_ticket_unsubscribe',
      data: { reference_number: '42' }
    })
  })

  it('updates the store without sending when no socket is open', () => {
    subscribePortalTicket('42')
    expect(portalTickets.activeTicketNumber).toBe('42')
    expect(portalTickets.setActiveTicket).toHaveBeenCalledWith('42')

    unsubscribePortalTicket('42')
    expect(portalTickets.activeTicketNumber).toBe('')
    expect(portalTickets.clearActiveTicket).toHaveBeenCalledWith('42')
  })
})
