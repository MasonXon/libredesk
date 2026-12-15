export const PORTAL_STATUS_PILL_CLASS =
  'inline-flex min-h-5 max-w-[8rem] shrink-0 items-center justify-center truncate whitespace-nowrap rounded-xl px-[7px] text-[11px] font-semibold leading-5'

const PORTAL_STATUS_KEYS = new Set(['open', 'waiting', 'resolved'])

// The backend labels a ticket in its own request locale, which can differ from the SPA locale.
const DEFAULT_STATUS_LABELS = new Set([
  'In progress',
  'Awaiting your reply',
  'Resolved',
  '处理中',
  '等待您的回复',
  '已解决'
])

const portalStatusKey = (statusKey) =>
  PORTAL_STATUS_KEYS.has(statusKey) ? statusKey : 'open'

export const portalStatusLabel = (t, statusKey, statusLabel) => {
  if (statusLabel && !DEFAULT_STATUS_LABELS.has(statusLabel)) return statusLabel
  return t(`portal.status.${portalStatusKey(statusKey)}`)
}

export const portalTicketStatusClass = (status) => {
  if (status === 'resolved') {
    return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
  }
  if (status === 'waiting') {
    return 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
  }
  return 'bg-blue-50 text-blue-700 dark:bg-blue-950 dark:text-blue-300'
}
