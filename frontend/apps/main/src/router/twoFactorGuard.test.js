// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import api from '@main/api'
import { usePortalStore } from '@main/stores/portal'
import { twoFactorSetupRedirect } from './index'

describe('twoFactorSetupRedirect', () => {
  it('moves a forced contact to the portal profile and keeps the target', () => {
    const target = twoFactorSetupRedirect(
      { path: '/portal/tickets/1', query: {}, fullPath: '/portal/tickets/1' },
      { isContact: true, isAgent: false, redirectTo: '/portal?setup2fa=1' }
    )
    expect(target).toBe('/portal/account/profile?setup2fa=1&next=%2Fportal%2Ftickets%2F1')
  })

  it('moves a forced agent to the agent profile and keeps the target', () => {
    const target = twoFactorSetupRedirect(
      { path: '/admin/general', query: {}, fullPath: '/admin/general' },
      { isContact: false, isAgent: true, redirectTo: '/account/profile?setup2fa=1' }
    )
    expect(target).toBe('/account/profile?setup2fa=1&next=%2Fadmin%2Fgeneral')
  })

  it('allows the setup page itself', () => {
    const target = twoFactorSetupRedirect(
      { path: '/portal/account/profile', query: { setup2fa: '1' }, fullPath: '/portal/account/profile?setup2fa=1' },
      { isContact: true, isAgent: false, redirectTo: '/portal?setup2fa=1' }
    )
    expect(target).toBeNull()
  })

  it('leaves normal sessions alone', () => {
    const target = twoFactorSetupRedirect(
      { path: '/inboxes/assigned', query: {}, fullPath: '/inboxes/assigned' },
      { isContact: false, isAgent: true, redirectTo: '/inboxes/assigned' }
    )
    expect(target).toBeNull()
  })
})

describe('twoFactorSetupRedirect with the real portal store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('stops bouncing a restricted agent once the refreshed session clears the setup target', async () => {
    const getPortalSession = vi.spyOn(api, 'getPortalSession')
    const store = usePortalStore()

    getPortalSession.mockResolvedValueOnce({
      data: {
        data: {
          authenticated: true,
          user: { type: 'agent', totp_enabled: false },
          redirect_to: '/account/profile?setup2fa=1'
        }
      }
    })
    await store.fetchSession(true)

    expect(
      twoFactorSetupRedirect(
        { path: '/inboxes/assigned', query: {}, fullPath: '/inboxes/assigned' },
        store
      )
    ).toBe('/account/profile?setup2fa=1&next=%2Finboxes%2Fassigned')

    getPortalSession.mockResolvedValueOnce({
      data: {
        data: {
          authenticated: true,
          user: { type: 'agent', totp_enabled: true },
          redirect_to: '/inboxes/assigned'
        }
      }
    })
    await store.fetchSession(true)

    expect(store.redirectTo).toBe('/inboxes/assigned')
    expect(
      twoFactorSetupRedirect(
        { path: '/inboxes/assigned', query: {}, fullPath: '/inboxes/assigned' },
        store
      )
    ).toBeNull()
  })

  it('clears a stale setup target when the portal session is unauthorized', async () => {
    const getPortalSession = vi.spyOn(api, 'getPortalSession')
    const store = usePortalStore()

    getPortalSession.mockResolvedValueOnce({
      data: {
        data: {
          authenticated: true,
          user: { type: 'agent', totp_enabled: false },
          redirect_to: '/account/profile?setup2fa=1'
        }
      }
    })
    await store.fetchSession(true)
    expect(store.redirectTo).toBe('/account/profile?setup2fa=1')

    getPortalSession.mockRejectedValueOnce({ response: { status: 401 } })
    await expect(store.fetchSession(true)).resolves.toBe(false)

    expect(store.redirectTo).toBe('')
    expect(
      twoFactorSetupRedirect(
        { path: '/inboxes/assigned', query: {}, fullPath: '/inboxes/assigned' },
        store
      )
    ).toBeNull()
  })
})
