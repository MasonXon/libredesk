// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useWidgetStore } from './widget.js'

const setParentOrigin = (value) => {
  window.history.replaceState({}, '', value ? `/?parent_origin=${encodeURIComponent(value)}` : '/')
}

const stubParent = () => {
  const postMessage = vi.fn()
  vi.stubGlobal('parent', { postMessage })
  return postMessage
}

beforeEach(() => {
  setActivePinia(createPinia())
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('parent messages', () => {
  test('sends widget state changes to the validated parent origin', () => {
    setParentOrigin('https://example.com')
    const post = stubParent()
    const store = useWidgetStore()

    store.expandWidget()
    store.collapseWidget()
    store.closeWidget()

    expect(post.mock.calls).toEqual([
      [{ type: 'EXPAND_WIDGET' }, 'https://example.com'],
      [{ type: 'COLLAPSE_WIDGET' }, 'https://example.com'],
      [{ type: 'CLOSE_WIDGET' }, 'https://example.com']
    ])
  })

  test.each([null, 'https://example.com/path', 'javascript:alert(1)'])('does not send without a valid parent origin: %s', (value) => {
    setParentOrigin(value)
    const post = stubParent()
    const store = useWidgetStore()

    store.expandWidget()
    store.collapseWidget()
    store.closeWidget()

    expect(post).not.toHaveBeenCalled()
  })
})
