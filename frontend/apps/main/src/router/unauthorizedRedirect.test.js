// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { unauthorizedRedirect } from './index'

describe('unauthorizedRedirect', () => {
  it('ignores the login routes', () => {
    expect(
      unauthorizedRedirect({ path: '/', fullPath: '/?next=%2Finboxes%2Fassigned' })
    ).toBeNull()
    expect(
      unauthorizedRedirect({
        path: '/portal/login',
        fullPath: '/portal/login?next=%2Fportal%2Ftickets%2F1'
      })
    ).toBeNull()
  })

  it('sends portal routes to the portal login', () => {
    expect(unauthorizedRedirect({ path: '/portal', fullPath: '/portal' })).toBe(
      '/portal/login?next=%2Fportal'
    )
    expect(
      unauthorizedRedirect({
        path: '/portal/tickets/42',
        fullPath: '/portal/tickets/42?tab=activity'
      })
    ).toBe('/portal/login?next=%2Fportal%2Ftickets%2F42%3Ftab%3Dactivity')
  })

  it('sends agent routes to the main login', () => {
    expect(
      unauthorizedRedirect({
        path: '/inboxes/assigned',
        fullPath: '/inboxes/assigned?filter=mine'
      })
    ).toBe('/?next=%2Finboxes%2Fassigned%3Ffilter%3Dmine')
  })
})
