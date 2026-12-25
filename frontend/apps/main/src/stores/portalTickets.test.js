// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { usePortalTicketsStore } from './portalTickets'

const { getPortalTickets } = vi.hoisted(() => ({ getPortalTickets: vi.fn() }))

vi.mock('@main/api', () => ({ default: { getPortalTickets } }))

const listResponse = {
  data: { data: { tickets: [{ reference_number: '123' }], total: 1, page: 1, total_pages: 1 } }
}

beforeEach(() => {
  setActivePinia(createPinia())
  getPortalTickets.mockResolvedValue(listResponse)
  vi.useFakeTimers()
  vi.clearAllMocks()
})

afterEach(() => {
  vi.clearAllTimers()
  vi.useRealTimers()
})

describe('portal ticket push events', () => {
  it('debounces a burst of list events into one refresh', async () => {
    const store = usePortalTicketsStore()

    store.handlePortalMessage({ type: 'portal_list_event', data: { reference_number: '123', kind: 'message' } })
    await vi.advanceTimersByTimeAsync(100)
    store.handlePortalMessage({ type: 'portal_list_event', data: { reference_number: '123', kind: 'update' } })
    await vi.advanceTimersByTimeAsync(100)
    store.handlePortalMessage({ type: 'portal_list_event', data: { reference_number: '123', kind: 'read' } })

    expect(getPortalTickets).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(249)
    expect(getPortalTickets).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)

    expect(getPortalTickets).toHaveBeenCalledExactlyOnceWith({ status: 'open', page: 1 })
  })

  it('advances the detail refresh sequence only for the active ticket', () => {
    const store = usePortalTicketsStore()
    store.setActiveTicket('123')

    store.handlePortalMessage({ type: 'portal_ticket_event', data: { reference_number: '999', kind: 'message' } })
    expect(store.ticketRefreshSeq).toBe(0)
    expect(store.lastTicketEventKind).toBe('')

    store.handlePortalMessage({ type: 'portal_ticket_event', data: { reference_number: 123, kind: 'update' } })
    expect(store.ticketRefreshSeq).toBe(1)
    expect(store.lastTicketEventKind).toBe('update')

    store.setActiveTicket('')
    store.handlePortalMessage({ type: 'portal_ticket_event', data: { reference_number: '123', kind: 'message' } })
    expect(store.ticketRefreshSeq).toBe(1)
  })

  it('clears the active ticket only when the number matches', () => {
    const store = usePortalTicketsStore()
    store.setActiveTicket('123')

    store.clearActiveTicket('999')
    expect(store.activeTicketNumber).toBe('123')
    store.clearActiveTicket('123')
    expect(store.activeTicketNumber).toBe('')
  })

  it('resyncs the list and detail for an active ticket', async () => {
    const store = usePortalTicketsStore()
    store.setActiveTicket('123')

    store.resync()

    expect(getPortalTickets).toHaveBeenCalledExactlyOnceWith({ status: 'open', page: 1 })
    expect(store.ticketRefreshSeq).toBe(1)
    expect(store.lastTicketEventKind).toBe('resync')
  })

  it('does not resync a detail ticket when none is active', async () => {
    const store = usePortalTicketsStore()

    store.resync()

    expect(getPortalTickets).toHaveBeenCalledExactlyOnceWith({ status: 'open', page: 1 })
    expect(store.ticketRefreshSeq).toBe(0)
  })

  it('clears pending list refreshes and push state on reset', async () => {
    const store = usePortalTicketsStore()
    store.setActiveTicket('123')
    store.handlePortalMessage({ type: 'portal_ticket_event', data: { reference_number: '123', kind: 'message' } })
    store.handlePortalMessage({ type: 'portal_list_event', data: { reference_number: '123', kind: 'message' } })
    const fetchSeq = store.fetchSeq

    store.reset()
    await vi.advanceTimersByTimeAsync(250)

    expect(getPortalTickets).not.toHaveBeenCalled()
    expect(store.activeTicketNumber).toBe('')
    expect(store.ticketRefreshSeq).toBe(0)
    expect(store.lastTicketEventKind).toBe('')
    expect(store.fetchSeq).toBe(fetchSeq + 1)
  })
})
