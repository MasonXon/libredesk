// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref, nextTick } from 'vue'
import api from '@main/api'
import { useLinkPreviews } from './useLinkPreviews.js'

vi.mock('@main/api', () => ({
  default: {
    getLinkPreviews: vi.fn()
  }
}))

const flushPromises = async () => {
  await Promise.resolve()
  await Promise.resolve()
  await nextTick()
}

describe('useLinkPreviews', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  it('debounces, deduplicates, batches and caches previews', async () => {
    api.getLinkPreviews.mockResolvedValue({
      data: {
        data: {
          previews: [
            { url: 'https://example.com/a', title: 'A' },
            { url: 'https://example.com/b', title: 'B' }
          ]
        }
      }
    })

    const first = useLinkPreviews([
      'https://example.com/a',
      'https://example.com/a',
      'javascript:alert(1)',
      'https://example.com/b'
    ])
    const second = useLinkPreviews(['https://example.com/a'])

    await vi.advanceTimersByTimeAsync(30)
    await flushPromises()

    expect(api.getLinkPreviews).toHaveBeenCalledTimes(1)
    expect(api.getLinkPreviews).toHaveBeenCalledWith(
      ['https://example.com/a', 'https://example.com/b'],
      { portal: false }
    )
    expect(first.previews.value).toHaveLength(2)
    expect(second.previews.value).toEqual([{ url: 'https://example.com/a', title: 'A' }])

    const cached = useLinkPreviews(['https://example.com/a'])
    await vi.advanceTimersByTimeAsync(30)
    expect(api.getLinkPreviews).toHaveBeenCalledTimes(1)
    expect(cached.previews.value[0].title).toBe('A')
  })

  it('does not cache request failures and uses the portal endpoint option', async () => {
    api.getLinkPreviews.mockRejectedValue(new Error('offline'))

    const previews = useLinkPreviews(ref(['https://example.com/portal']), 'portal')
    await vi.advanceTimersByTimeAsync(30)
    await flushPromises()

    expect(api.getLinkPreviews).toHaveBeenCalledWith(
      ['https://example.com/portal'],
      { portal: true }
    )
    expect(previews.previews.value).toEqual([])

    useLinkPreviews(['https://example.com/portal'], 'portal')
    await vi.advanceTimersByTimeAsync(30)
    await flushPromises()
    expect(api.getLinkPreviews).toHaveBeenCalledTimes(2)
  })

  it('splits requests into batches of at most eight URLs', async () => {
    api.getLinkPreviews.mockResolvedValue({ data: { data: { previews: [] } } })
    const urls = Array.from({ length: 9 }, (_, index) => `https://example.com/${index}`)

    useLinkPreviews(urls)
    await vi.advanceTimersByTimeAsync(30)
    await flushPromises()

    expect(api.getLinkPreviews).toHaveBeenCalledTimes(2)
    expect(api.getLinkPreviews.mock.calls[0][0]).toHaveLength(8)
    expect(api.getLinkPreviews.mock.calls[1][0]).toEqual(['https://example.com/8'])
  })
})
