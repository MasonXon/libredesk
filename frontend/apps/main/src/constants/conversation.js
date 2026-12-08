export const CONVERSATION_LIST_TYPE = {
  ASSIGNED: 'assigned',
  UNASSIGNED: 'unassigned',
  TEAM_UNASSIGNED: 'team_unassigned',
  VIEW: 'view',
  ALL: 'all',
  MENTIONED: 'mentioned',
  LIVECHAT: 'livechat'
}

export const LIVECHAT_CHANNEL_FILTER = { model: 'inboxes', field: 'channel', operator: 'equals', value: 'livechat' }

export const CONVERSATION_DEFAULT_STATUSES = {
  OPEN: 'Open',
  SNOOZED: 'Snoozed',
  RESOLVED: 'Resolved',
  CLOSED: 'Closed',
}

export const CONVERSATION_DEFAULT_STATUSES_LIST = Object.values(CONVERSATION_DEFAULT_STATUSES);

export const CONVERSATION_STATUS_DOT_CLASSES = {
  open: 'bg-success',
  snoozed: 'bg-warning',
  resolved: 'bg-primary',
  closed: 'bg-border-strong'
}

export const MACRO_CONTEXT = {
  REPLY: 'reply',
  NEW_CONVERSATION: 'new-conversation'
}

export const TAG_ACTION = {
  ADD: 'add_tags',
  SET: 'set_tags',
  REMOVE: 'remove_tags'
}
