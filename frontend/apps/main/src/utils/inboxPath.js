// Only the primary inbox lists belong in the Inbox nav target; team and view
// inboxes have their own sidebar entries and must not hijack it.
const PRIMARY_INBOX_PATH = /^\/inboxes\/(assigned|unassigned|all|mentioned)(\/conversation\/[^/]+)?$/

export const isPrimaryInboxPath = (path) =>
  typeof path === 'string' && PRIMARY_INBOX_PATH.test(path)

export const primaryInboxTarget = (path, isMobile = false) => {
  if (!isPrimaryInboxPath(path)) return { name: 'inboxes' }
  return isMobile ? path.replace(/\/conversation\/[^/]+$/, '') : path
}
