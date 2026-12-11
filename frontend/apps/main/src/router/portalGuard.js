// Contacts and agents share one session, so every navigation is sorted by role.
// Returns the route to redirect to, or null when the target is allowed.
export function portalRedirect (to, session) {
  const isPortalPath = to.path === '/portal' || to.path.startsWith('/portal/')

  if (to.name === 'portal-login') {
    if (session.isContact) return '/portal'
    if (session.isAgent) return '/inboxes/assigned'
    return null
  }

  if (isPortalPath) {
    if (session.isContact) return null
    return session.isAgent ? '/inboxes/assigned' : '/portal/login'
  }

  return session.isContact ? '/portal' : null
}
