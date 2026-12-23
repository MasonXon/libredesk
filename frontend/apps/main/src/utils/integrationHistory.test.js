import { describe, expect, it } from 'vitest'
import { clampHistoryPage, historyHTTPStatusKey } from './integrationHistory.js'

describe('clampHistoryPage', () => {
  it.each([
    [3, 0, 1],
    [3, 2, 2],
    [1, 0, 1],
    [2, 5, 2],
    [0, 3, 1],
    [undefined, 0, 1]
  ])('clamps page %s against %s pages to %s', (page, totalPages, want) => {
    expect(clampHistoryPage(page, totalPages)).toBe(want)
  })
})

describe('historyHTTPStatusKey', () => {
  it('distinguishes upstream from response failures', () => {
    expect(historyHTTPStatusKey({ http_status: 502, http_status_scope: 'upstream' }))
      .toBe('admin.integrations.history.httpStatus.upstream')
    expect(historyHTTPStatusKey({ http_status: 403, http_status_scope: 'response' }))
      .toBe('admin.integrations.history.httpStatus.response')
  })

  it('falls back to the generic label for rows without a scope', () => {
    expect(historyHTTPStatusKey({ http_status: 500, http_status_scope: '' }))
      .toBe('admin.integrations.history.httpStatus.generic')
  })

  it('returns no label when there is no status', () => {
    expect(historyHTTPStatusKey({ http_status: 0 })).toBeNull()
    expect(historyHTTPStatusKey(null)).toBeNull()
  })
})
