// Contacts and agents share one session, so every navigation is sorted by role.
// Returns the route to redirect to, or null when the target is allowed.
export function portalRedirect (to, session) {
  const isPortalPath = to.path === '/portal' || to.path.startsWith('/portal/')

  if (to.name === 'portal-login') {
    if (to.query?.two_factor_challenge) return null
    if (session.isContact) return '/portal'
    if (session.isAgent) return '/inboxes/assigned'
    return null
  }

  if (isPortalPath) {
    if (session.isContact) return null
    if (session.isAgent) return '/inboxes/assigned'
    return `/portal/login?next=${encodeURIComponent(to.fullPath || to.path)}`
  }

  return session.isContact ? '/portal' : null
}
