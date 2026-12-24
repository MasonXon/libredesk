import { describe, expect, it } from 'vitest'
import { isPrimaryInboxPath, primaryInboxTarget } from './inboxPath'

describe('isPrimaryInboxPath', () => {
  it('accepts the primary inbox lists, with or without an open conversation', () => {
    for (const path of [
      '/inboxes/assigned',
      '/inboxes/mentioned',
      '/inboxes/unassigned',
      '/inboxes/all',
      '/inboxes/assigned/conversation/8a5b8c0e-1f2d-4c3b-9a7e-2f6d1c0b9a7e'
    ]) {
      expect(isPrimaryInboxPath(path)).toBe(true)
    }
  })

  it('rejects team, view, livechat, search and empty paths', () => {
    for (const path of [
      '',
      '/inboxes',
      '/inboxes/teams/1',
      '/inboxes/teams/1/conversation/abc',
      '/inboxes/views/2',
      '/inboxes/livechat',
      '/inboxes/search',
      '/contacts'
    ]) {
      expect(isPrimaryInboxPath(path)).toBe(false)
    }
  })
})

describe('primaryInboxTarget', () => {
  it('keeps the remembered primary inbox path on desktop', () => {
    expect(primaryInboxTarget('/inboxes/all', false)).toBe('/inboxes/all')
    expect(primaryInboxTarget('/inboxes/all/conversation/abc', false)).toBe(
      '/inboxes/all/conversation/abc'
    )
  })

  it('drops an open conversation on mobile', () => {
    expect(primaryInboxTarget('/inboxes/all/conversation/abc', true)).toBe('/inboxes/all')
  })

  it('falls back to the inbox when the remembered path is not a primary inbox', () => {
    expect(primaryInboxTarget('/inboxes/teams/1', false)).toEqual({ name: 'inboxes' })
    expect(primaryInboxTarget('/inboxes/views/2/conversation/abc', true)).toEqual({
      name: 'inboxes'
    })
    expect(primaryInboxTarget('', false)).toEqual({ name: 'inboxes' })
  })
})
