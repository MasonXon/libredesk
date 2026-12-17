// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { useUnreadCount } from './useUnreadCount.js'

const chat = vi.hoisted(() => ({ store: null }))

vi.mock('@widget/store/chat.js', () => ({ useChatStore: () => chat.store }))

const setParentOrigin = (value) => {
  window.history.replaceState({}, '', value ? `/?parent_origin=${encodeURIComponent(value)}` : '/')
}

const stubParent = () => {
  const postMessage = vi.fn()
  vi.stubGlobal('parent', { postMessage })
  return postMessage
}

beforeEach(() => {
  chat.store = { getConversations: [{ unread_message_count: 2 }, { unread_message_count: 1 }] }
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('unread count messages', () => {
  test('sends the total to the validated parent origin', () => {
    setParentOrigin('https://example.com')
    const post = stubParent()

    useUnreadCount()

    expect(post).toHaveBeenCalledWith({ type: 'UPDATE_UNREAD_COUNT', count: 3 }, 'https://example.com')
  })

  test.each([null, 'https://example.com/path'])('does not send without a valid parent origin: %s', (value) => {
    setParentOrigin(value)
    const post = stubParent()

    useUnreadCount()

    expect(post).not.toHaveBeenCalled()
  })
})
