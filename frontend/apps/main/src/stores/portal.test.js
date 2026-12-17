// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { usePortalStore } from './portal'

const { getPortalSession, logout, resetTickets } = vi.hoisted(() => ({
  getPortalSession: vi.fn(),
  logout: vi.fn(),
  resetTickets: vi.fn()
}))

vi.mock('@main/api', () => ({ default: { getPortalSession, logout } }))
vi.mock('@main/stores/portalTickets', () => ({
  usePortalTicketsStore: () => ({ reset: resetTickets })
}))

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
})

describe('portal two-factor deadline', () => {
  it('keeps the login deadline when the portal session endpoint fails', async () => {
    getPortalSession.mockRejectedValue(new Error('not found'))
    const store = usePortalStore()
    store.setTwoFactorDeadline(1_700_000_000)

    await store.fetchSession(true)

    expect(store.authenticated).toBe(false)
    expect(store.twoFactorDeadline).toBe(1_700_000_000)
  })

  it('uses the deadline returned by a successful session fetch', async () => {
    getPortalSession.mockResolvedValue({
      data: { data: { authenticated: true, user: { type: 'agent' }, two_factor_deadline: 1_800_000_000 } }
    })
    const store = usePortalStore()

    await store.fetchSession(true)

    expect(store.twoFactorDeadline).toBe(1_800_000_000)
  })

  it('clears the deadline on logout', async () => {
    logout.mockResolvedValue({})
    const store = usePortalStore()
    store.setTwoFactorDeadline(1_700_000_000)

    await store.logout()

    expect(store.twoFactorDeadline).toBe(0)
    expect(resetTickets).toHaveBeenCalled()
  })
})

describe('portal session fetch', () => {
  it('keeps the existing session when the request fails with a network error', async () => {
    const store = usePortalStore()
    store.authenticated = true
    store.user = { type: 'agent', email: 'agent@example.com' }
    store.redirectTo = '/inboxes/assigned'
    getPortalSession.mockRejectedValue(new Error('network error'))

    await expect(store.fetchSession(true)).resolves.toBe(true)

    expect(store.authenticated).toBe(true)
    expect(store.user).toEqual({ type: 'agent', email: 'agent@example.com' })
    expect(store.redirectTo).toBe('/inboxes/assigned')
    expect(store.loaded).toBe(false)
  })

  it('keeps the existing session when the request fails with a server error', async () => {
    const store = usePortalStore()
    store.authenticated = true
    store.user = { type: 'contact', email: 'contact@example.com' }
    store.redirectTo = '/portal'
    getPortalSession.mockRejectedValue({ response: { status: 503 } })

    await expect(store.fetchSession(true)).resolves.toBe(true)

    expect(store.authenticated).toBe(true)
    expect(store.user).toEqual({ type: 'contact', email: 'contact@example.com' })
    expect(store.redirectTo).toBe('/portal')
    expect(store.loaded).toBe(false)
  })

  it.each([401, 403])('clears the session when the request fails with %i', async (status) => {
    const store = usePortalStore()
    store.authenticated = true
    store.user = { type: 'contact', email: 'contact@example.com' }
    store.redirectTo = '/portal'
    store.loaded = true
    getPortalSession.mockRejectedValue({ response: { status } })

    await expect(store.fetchSession(true)).resolves.toBe(false)

    expect(store.authenticated).toBe(false)
    expect(store.user).toBeNull()
    expect(store.redirectTo).toBe('')
    expect(store.loaded).toBe(true)
  })
})
