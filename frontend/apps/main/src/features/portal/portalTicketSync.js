export function mergePortalTicket(current, latest) {
  if (!current) return latest
  const byId = new Map()
  for (const message of current.messages || []) {
    byId.set(message.id, message)
  }
  for (const message of latest.messages || []) {
    byId.set(message.id, message)
  }
  const messages = Array.from(byId.values()).sort((a, b) => a.id - b.id)
  return {
    ...latest,
    page: Math.max(current.page || 1, latest.page || 1),
    total_pages: latest.total_pages,
    messages
  }
}
