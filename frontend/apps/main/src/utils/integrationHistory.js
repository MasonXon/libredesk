// Keeps the page within the pages the API can actually return.
export function clampHistoryPage (page, totalPages) {
  const upper = Math.max(1, Number(totalPages) || 0)
  const value = Number(page) || 1
  if (value < 1) return 1
  return value > upper ? upper : value
}

// Picks the status copy matching whether the HTTP code came from Scion or from
// the response sent to the caller.
export function historyHTTPStatusKey (item) {
  if (!item || !item.http_status) return null
  if (item.http_status_scope === 'upstream') return 'admin.integrations.history.httpStatus.upstream'
  if (item.http_status_scope === 'response') return 'admin.integrations.history.httpStatus.response'
  return 'admin.integrations.history.httpStatus.generic'
}
