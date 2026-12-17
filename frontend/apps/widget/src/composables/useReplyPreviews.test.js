// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { nextTick } from 'vue'
import { useReplyPreviews } from './useReplyPreviews.js'

const state = vi.hoisted(() => ({
  conversations: [],
  postMessage: null
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key) => key, locale: { value: 'en' } })
}))
vi.mock('@widget/store/widget.js', () => ({
  useWidgetStore: () => ({ isDark: false, isOpen: false, config: { brand_name: 'Support' } })
}))
vi.mock('@widget/store/chat.js', () => ({
  useChatStore: () => ({ getConversations: state.conversations })
}))
vi.mock('@widget/store/user.js', () => ({
  useUserStore: () => ({ userID: 1 })
}))
vi.mock('@shared-ui/utils/string.js', () => ({
  getTextFromHTML: (value) => value
}))

const setParentOrigin = (value) => {
  window.history.replaceState({}, '', value ? `/?parent_origin=${encodeURIComponent(value)}` : '/')
}

const stubParent = () => {
  state.postMessage = vi.fn()
  vi.stubGlobal('parent', { postMessage: state.postMessage })
}

beforeEach(() => {
  state.conversations = [{
    uuid: 'conversation-1',
    unread_message_count: 1,
    unread_messages: [{
      uuid: 'message-1',
      created_at: new Date().toISOString(),
      author: { type: 'agent', first_name: 'Ada' },
      text_content: 'Hello'
    }]
  }]
  const element = document.createElement('div')
  element.className = 'libredesk-widget-app'
  document.body.append(element)
})

afterEach(() => {
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

describe('reply preview messages', () => {
  test('sends previews to the validated parent origin', async () => {
    setParentOrigin('https://example.com')
    stubParent()

    useReplyPreviews()
    await nextTick()

    await vi.waitFor(() => {
      expect(state.postMessage).toHaveBeenCalledWith(
        expect.objectContaining({ type: 'REPLY_PREVIEWS' }),
        'https://example.com'
      )
    })
  })

  test.each([null, 'https://example.com/path'])('does not send without a valid parent origin: %s', async (value) => {
    setParentOrigin(value)
    stubParent()

    useReplyPreviews()
    await nextTick()
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(state.postMessage).not.toHaveBeenCalled()
  })
})
