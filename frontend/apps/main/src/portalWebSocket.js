import { usePortalTicketsStore } from './stores/portalTickets'
import { PORTAL_WS_EVENT } from './constants/websocket'

export class PortalWebSocketClient {
  constructor() {
    this.socket = null
    this.reconnectInterval = 1000
    this.maxReconnectInterval = 30000
    this.reconnectAttempts = 0
    this.maxReconnectAttempts = 50
    this.isReconnecting = false
    this.reconnectTimer = null
    this.manualClose = false
    this.pingInterval = null
    this.lastPong = Date.now()
    this.portalTickets = usePortalTicketsStore()
    this.onOnline = this.handleResume.bind(this)
    this.onFocus = this.handleResume.bind(this)
    this.onVisibilityChange = () => {
      if (document.visibilityState === 'visible') this.handleResume()
    }
  }

  init() {
    this.setupNetworkListeners()
    this.connect()
  }

  connect() {
    if (this.isReconnecting || this.manualClose) return
    if (this.socket) this.socket.close()

    try {
      this.socket = new WebSocket('/portal/ws')
      this.socket.addEventListener('open', this.handleOpen.bind(this))
      this.socket.addEventListener('message', this.handleMessage.bind(this))
      this.socket.addEventListener('error', this.handleError.bind(this))
      this.socket.addEventListener('close', this.handleClose.bind(this))
    } catch {
      this.reconnect()
    }
  }

  handleOpen(event) {
    if (event.target !== this.socket) return
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    const wasReconnect = this.reconnectAttempts > 0
    this.reconnectInterval = 1000
    this.reconnectAttempts = 0
    this.isReconnecting = false
    this.lastPong = Date.now()
    this.setupPing()
    this.subscribeActiveTicket()
    if (wasReconnect) {
      this.portalTickets.resync()
    }
  }

  handleMessage(event) {
    if (event.target !== this.socket) return
    if (!event.data) return
    if (event.data === 'pong') {
      this.lastPong = Date.now()
      return
    }

    let payload
    try {
      payload = JSON.parse(event.data)
    } catch {
      return
    }
    if (payload?.type === PORTAL_WS_EVENT.ERROR) {
      console.warn('Portal WebSocket error:', payload.data)
      return
    }
    if (
      payload?.type === PORTAL_WS_EVENT.TICKET_EVENT ||
      payload?.type === PORTAL_WS_EVENT.LIST_EVENT
    ) {
      this.portalTickets.handlePortalMessage(payload)
    }
  }

  handleError(event) {
    if (event.target !== this.socket) return
    this.reconnect()
  }

  handleClose(event) {
    if (event.target !== this.socket) return
    this.clearPing()
    if (!this.manualClose) {
      this.reconnect()
    }
  }

  handleResume() {
    if (this.manualClose) return
    if (this.socket?.readyState === WebSocket.OPEN) {
      this.portalTickets.resync()
      return
    }
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    this.reconnectAttempts = 0
    this.reconnectInterval = 1000
    this.isReconnecting = false
    this.reconnect()
  }

  reconnect() {
    if (this.isReconnecting || this.manualClose) return
    if (this.reconnectAttempts >= this.maxReconnectAttempts) return

    this.isReconnecting = true
    this.reconnectAttempts++
    this.reconnectTimer = setTimeout(() => {
      this.isReconnecting = false
      this.reconnectTimer = null
      this.connect()
      this.reconnectInterval = Math.min(this.reconnectInterval * 1.5, this.maxReconnectInterval)
    }, this.reconnectInterval)
  }

  setupNetworkListeners() {
    window.addEventListener('online', this.onOnline)
    window.addEventListener('focus', this.onFocus)
    document.addEventListener('visibilitychange', this.onVisibilityChange)
  }

  setupPing() {
    this.clearPing()
    this.pingInterval = setInterval(() => {
      if (this.socket?.readyState === WebSocket.OPEN) {
        try {
          this.socket.send('ping')
          if (Date.now() - this.lastPong > 90000) {
            this.socket.close()
          }
        } catch {
          this.reconnect()
        }
      }
    }, 30000)
  }

  clearPing() {
    if (this.pingInterval) {
      clearInterval(this.pingInterval)
      this.pingInterval = null
    }
  }

  send(message) {
    if (this.socket?.readyState !== WebSocket.OPEN) return
    this.socket.send(JSON.stringify(message))
  }

  subscribeActiveTicket() {
    const number = this.portalTickets.activeTicketNumber
    if (!number) return
    this.send({
      type: PORTAL_WS_EVENT.TICKET_SUBSCRIBE,
      data: { reference_number: String(number) }
    })
  }

  close() {
    this.manualClose = true
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    this.clearPing()
    window.removeEventListener('online', this.onOnline)
    window.removeEventListener('focus', this.onFocus)
    document.removeEventListener('visibilitychange', this.onVisibilityChange)
    if (this.socket) {
      this.socket.close()
      this.socket = null
    }
  }
}

let portalWSClient

export function initPortalWS() {
  if (!portalWSClient) {
    portalWSClient = new PortalWebSocketClient()
    portalWSClient.init()
  }
  return portalWSClient
}

export function closePortalWS() {
  portalWSClient?.close()
  portalWSClient = null
}

export function subscribePortalTicket(number) {
  usePortalTicketsStore().setActiveTicket(number)
  portalWSClient?.subscribeActiveTicket()
}

export function unsubscribePortalTicket(number) {
  portalWSClient?.send({
    type: PORTAL_WS_EVENT.TICKET_UNSUBSCRIBE,
    data: { reference_number: String(number) }
  })
  usePortalTicketsStore().clearActiveTicket(number)
}
