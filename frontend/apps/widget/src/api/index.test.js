// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from 'vitest'
import { setVisitorToken } from './index.js'

const setParentOrigin = (value) => {
  window.history.replaceState({}, '', value ? `/?parent_origin=${encodeURIComponent(value)}` : '/')
}

const stubParent = () => {
  const postMessage = vi.fn()
  vi.stubGlobal('parent', { postMessage })
  return postMessage
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('parent messages', () => {
  test('sends the visitor token to the validated parent origin', () => {
    setParentOrigin('https://example.com')
    const post = stubParent()

    setVisitorToken('visitor-token')

    expect(post).toHaveBeenCalledWith({ type: 'STORE_VISITOR_TOKEN', token: 'visitor-token' }, 'https://example.com')
  })

  test.each([null, 'javascript:alert(1)'])('does not send without a valid parent origin: %s', (value) => {
    setParentOrigin(value)
    const post = stubParent()

    setVisitorToken('visitor-token')

    expect(post).not.toHaveBeenCalled()
  })
})
