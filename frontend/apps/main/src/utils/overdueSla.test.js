import { describe, expect, test } from 'vitest'
import { getOverdueSlaDeadlines } from './overdueSla'

const NOW = Date.parse('2026-10-15T12:00:00Z')
const at = (minutes) => new Date(NOW + minutes * 60_000).toISOString()

describe('getOverdueSlaDeadlines', () => {
  test('returns no deadlines when the conversation has none', () => {
    expect(getOverdueSlaDeadlines({}, 'open', NOW)).toEqual([])
  })

  test('returns an overdue first response deadline', () => {
    const dueAt = at(-30)

    expect(getOverdueSlaDeadlines(
      { first_response_deadline_at: dueAt },
      'open',
      NOW
    )).toEqual([{
      key: 'first_response',
      title: 'admin.sla.firstResponseTime',
      dueAt,
      actualAt: undefined,
      sla: { status: 'overdue', value: '30m' }
    }])
  })

  test('does not return a deadline before it is due', () => {
    expect(getOverdueSlaDeadlines(
      { first_response_deadline_at: at(30) },
      'open',
      NOW
    )).toEqual([])
  })

  test('does not return a deadline that is due exactly now', () => {
    expect(getOverdueSlaDeadlines(
      { first_response_deadline_at: at(0) },
      'open',
      NOW
    )).toEqual([])
  })

  test('does not return completed deadlines, even when completed late', () => {
    expect(getOverdueSlaDeadlines({
      first_response_deadline_at: at(-30),
      first_reply_at: at(-60)
    }, 'open', NOW)).toEqual([])

    expect(getOverdueSlaDeadlines({
      next_response_deadline_at: at(-120),
      next_response_met_at: at(-30)
    }, 'open', NOW)).toEqual([])
  })

  test('returns no deadlines for resolved conversations', () => {
    const overdueConversation = { first_response_deadline_at: at(-30) }

    expect(getOverdueSlaDeadlines(
      { ...overdueConversation, resolved_at: at(-10) },
      'open',
      NOW
    )).toEqual([])
    expect(getOverdueSlaDeadlines(overdueConversation, 'resolved', NOW)).toEqual([])
  })

  test('sorts multiple overdue deadlines by due time', () => {
    const deadlines = getOverdueSlaDeadlines({
      next_response_deadline_at: at(-10),
      resolution_deadline_at: at(-20),
      first_response_deadline_at: at(-30)
    }, 'open', NOW)

    expect(deadlines.map(({ key }) => key)).toEqual([
      'first_response',
      'resolution',
      'next_response'
    ])
  })

  test('returns no deadlines when dueAt is missing', () => {
    expect(getOverdueSlaDeadlines({
      first_response_deadline_at: undefined,
      resolution_deadline_at: null,
      next_response_deadline_at: ''
    }, 'open', NOW)).toEqual([])
  })

  test('returns no deadlines for invalid dueAt values', () => {
    expect(getOverdueSlaDeadlines(
      { first_response_deadline_at: 'not-a-date' },
      'open',
      NOW
    )).toEqual([])
  })

  test('uses only the supplied clock', () => {
    const dueAt = at(-30)
    const conversation = { first_response_deadline_at: dueAt }
    const dueAtMillis = Date.parse(dueAt)

    expect(getOverdueSlaDeadlines(conversation, 'open', NOW)).toHaveLength(1)
    expect(getOverdueSlaDeadlines(
      conversation,
      'open',
      dueAtMillis - 60_000
    )).toEqual([])
    expect(getOverdueSlaDeadlines(
      conversation,
      'open',
      dueAtMillis + 60_000
    )).toMatchObject([{
      key: 'first_response',
      sla: { status: 'overdue', value: '1m' }
    }])
  })
})
