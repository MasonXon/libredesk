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
