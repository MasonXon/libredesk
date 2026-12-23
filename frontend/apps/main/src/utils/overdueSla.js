import { calculateSla } from './sla'

const SLA_DEADLINES = [
  { key: 'first_response', title: 'admin.sla.firstResponseTime', dueField: 'first_response_deadline_at', actualField: 'first_reply_at' },
  { key: 'resolution', title: 'admin.sla.resolutionTime', dueField: 'resolution_deadline_at', actualField: 'resolved_at' },
  { key: 'next_response', title: 'admin.sla.nextResponseTime', dueField: 'next_response_deadline_at', actualField: 'next_response_met_at' }
]

export function getOverdueSlaDeadlines (conversation, statusCategory, now) {
  if (conversation.resolved_at || statusCategory === 'resolved') return []
  return SLA_DEADLINES
    .map(({ key, title, dueField, actualField }) => ({
      key,
      title,
      dueAt: conversation[dueField],
      actualAt: conversation[actualField]
    }))
    .filter((deadline) => deadline.dueAt && !deadline.actualAt && Date.parse(deadline.dueAt) <= now)
    .map((deadline) => ({ ...deadline, sla: calculateSla(deadline.dueAt, null, now) }))
    .filter((deadline) => deadline.sla.status === 'overdue')
    .sort((a, b) => Date.parse(a.dueAt) - Date.parse(b.dueAt))
}
