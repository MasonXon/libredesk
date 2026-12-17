// @vitest-environment jsdom
import { beforeEach, describe, expect, test } from 'vitest'
import { getParentOrigin } from './parentOrigin.js'

const setQuery = (value) => {
  window.history.replaceState({}, '', value === undefined ? '/' : `/?parent_origin=${encodeURIComponent(value)}`)
}

describe('getParentOrigin', () => {
  beforeEach(() => setQuery(undefined))

  test.each([
    ['https://example.com', 'https://example.com'],
    ['http://localhost:3000', 'http://localhost:3000'],
    ['https://widget.example.com:8443', 'https://widget.example.com:8443']
  ])('accepts the http(s) origin %s', (value, want) => {
    setQuery(value)
    expect(getParentOrigin()).toBe(want)
  })

  test.each([
    ['missing', undefined],
    ['empty', ''],
    ['null', 'null'],
    ['relative', '/parent'],
    ['non-http', 'javascript:alert(1)'],
    ['ftp', 'ftp://example.com'],
    ['path', 'https://example.com/path'],
    ['query', 'https://example.com?x=1'],
    ['trailing slash', 'https://example.com/'],
    ['credentials', 'https://user:pass@example.com'],
    ['malformed', 'https://']
  ])('rejects %s', (_name, value) => {
    setQuery(value)
    expect(getParentOrigin()).toBe('')
  })
})
