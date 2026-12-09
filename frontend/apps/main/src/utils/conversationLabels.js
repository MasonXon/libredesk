// Statuses and priorities are stored and sent to the API by name. Only the
// built-in defaults have translations; admin-created ones keep their name.
const STATUS_KEYS = {
  open: 'globals.terms.open',
  snoozed: 'globals.terms.snoozed',
  resolved: 'globals.terms.resolved',
  closed: 'globals.terms.closed'
}

const PRIORITY_KEYS = {
  low: 'globals.terms.priorityLow',
  medium: 'globals.terms.priorityMedium',
  high: 'globals.terms.priorityHigh',
  urgent: 'globals.terms.priorityUrgent'
}

const translate = (t, keys, name) => {
  const key = keys[String(name || '').trim().toLowerCase()]
  return key ? t(key) : name
}

export const localizeStatus = (t, name) => translate(t, STATUS_KEYS, name)

export const localizePriority = (t, name) => translate(t, PRIORITY_KEYS, name)
