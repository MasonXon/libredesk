import { describe, expect, it } from 'vitest'
import { portalRedirect } from './portalGuard'

const anonymous = { isContact: false, isAgent: false }
const agent = { isContact: false, isAgent: true }
const contact = { isContact: true, isAgent: false }

const targets = {
  login: { name: 'login', path: '/' },
  portalLogin: { name: 'portal-login', path: '/portal/login' },
  portalTwoFactor: {
    name: 'portal-login',
    path: '/portal/login',
    query: { two_factor_challenge: 'challenge-id' }
  },
  portalHome: { name: 'portal-tickets', path: '/portal' },
  portalTicket: { name: 'portal-ticket', path: '/portal/tickets/123' },
  agentInbox: { name: 'inboxes', path: '/inboxes/assigned' }
}

describe('portalRedirect', () => {
  it('sends anonymous visitors from portal pages to the portal login', () => {
    expect(portalRedirect(targets.portalHome, anonymous)).toBe(
      '/portal/login?next=%2Fportal'
    )
    expect(portalRedirect(targets.portalTicket, anonymous)).toBe(
      '/portal/login?next=%2Fportal%2Ftickets%2F123'
    )
  })

  it('keeps anonymous visitors on the login pages', () => {
    expect(portalRedirect(targets.login, anonymous)).toBeNull()
    expect(portalRedirect(targets.portalLogin, anonymous)).toBeNull()
  })

  it('sends contacts from agent routes to the portal', () => {
    expect(portalRedirect(targets.login, contact)).toBe('/portal')
    expect(portalRedirect(targets.agentInbox, contact)).toBe('/portal')
    expect(portalRedirect(targets.portalLogin, contact)).toBe('/portal')
  })

  it('lets contacts use portal pages', () => {
    expect(portalRedirect(targets.portalHome, contact)).toBeNull()
    expect(portalRedirect(targets.portalTicket, contact)).toBeNull()
  })

  it('keeps agents out of the portal', () => {
    expect(portalRedirect(targets.portalHome, agent)).toBe('/inboxes/assigned')
    expect(portalRedirect(targets.portalLogin, agent)).toBe('/inboxes/assigned')
  })

  it('allows an existing portal session to reach the two-factor challenge', () => {
    expect(portalRedirect(targets.portalTwoFactor, contact)).toBeNull()
    expect(portalRedirect(targets.portalTwoFactor, agent)).toBeNull()
  })

  it('leaves agents on agent routes', () => {
    expect(portalRedirect(targets.agentInbox, agent)).toBeNull()
    expect(portalRedirect(targets.login, agent)).toBeNull()
  })
})
