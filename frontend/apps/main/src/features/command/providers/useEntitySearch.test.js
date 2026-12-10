import { describe, it, expect } from 'vitest'
import {
  messageLabel,
  conversationHint,
  uniqueMessageResults
} from '@main/features/command/providers/useEntitySearch'

describe('messageLabel', () => {
  it('prefers the highlighted snippet', () => {
    expect(messageLabel({ snippet: 'install docs', text_content: 'other' })).toBe('install docs')
  })

  it('collapses whitespace in the body', () => {
    expect(messageLabel({ text_content: 'line one\n\n  line two' })).toBe('line one line two')
  })

  it('truncates long bodies', () => {
    const label = messageLabel({ text_content: 'a'.repeat(200) })
    expect(label).toHaveLength(121)
    expect(label.endsWith('…')).toBe(true)
  })

  it('falls back to the conversation subject, then the reference number', () => {
    expect(messageLabel({ conversation_subject: 'Login fails' })).toBe('Login fails')
    expect(messageLabel({ conversation_reference_number: '42' })).toBe('#42')
  })
})

describe('conversationHint', () => {
  it('joins the reference number and subject', () => {
    expect(conversationHint({ conversation_reference_number: '42', conversation_subject: 'Login fails' })).toBe(
      '#42 · Login fails'
    )
  })

  it('keeps only the reference number when the conversation has no subject', () => {
    expect(conversationHint({ conversation_reference_number: '42', conversation_subject: null })).toBe(
      '#42'
    )
  })
})

describe('uniqueMessageResults', () => {
  it('drops messages from conversations already listed', () => {
    const conversations = [{ conversationUUID: 'a' }]
    const messages = [{ conversationUUID: 'a' }, { conversationUUID: 'b' }]
    expect(uniqueMessageResults(conversations, messages)).toEqual([{ conversationUUID: 'b' }])
  })

  it('keeps every message when no conversation matched', () => {
    const messages = [{ conversationUUID: 'a' }, { conversationUUID: 'b' }]
    expect(uniqueMessageResults([], messages)).toEqual(messages)
  })
})
