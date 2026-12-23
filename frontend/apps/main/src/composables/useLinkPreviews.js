import { computed, reactive, unref, watch } from 'vue'
import api from '@main/api'

const DEBOUNCE_MS = 30
const BATCH_SIZE = 8

const cache = reactive(new Map())
const inflight = new Set()
const pending = new Map()
let flushTimer = null

const validURLs = (input) => {
  const urls = []
  const seen = new Set()
  for (const value of unref(input) || []) {
    const rawURL = String(value || '').trim()
    if (!rawURL || seen.has(rawURL)) continue
    try {
      const parsed = new URL(rawURL)
      if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') continue
    } catch {
      continue
    }
    seen.add(rawURL)
    urls.push(rawURL)
  }
  return urls
}

const cacheKey = (surface, url) => `${surface}|${url}`

const loadBatch = async (surface, urls) => {
  let response
  try {
    response = await api.getLinkPreviews(urls, { portal: surface === 'portal' })
  } catch {
    for (const url of urls) inflight.delete(cacheKey(surface, url))
    return
  }

  const results = response.data?.data?.previews || []
  const byURL = new Map(results.map((preview) => [preview.url, preview]))
  for (const url of urls) {
    cache.set(cacheKey(surface, url), byURL.get(url) || null)
    inflight.delete(cacheKey(surface, url))
  }
}

const flushPending = () => {
  flushTimer = null
  const batches = new Map()
  for (const entry of pending.values()) {
    const batch = batches.get(entry.surface) || []
    batch.push(entry.url)
    batches.set(entry.surface, batch)
  }
  pending.clear()

  for (const [surface, urls] of batches) {
    for (let offset = 0; offset < urls.length; offset += BATCH_SIZE) {
      const batch = urls.slice(offset, offset + BATCH_SIZE)
      void loadBatch(surface, batch)
    }
  }
}

const enqueue = (surface, urls) => {
  let queued = false
  for (const url of urls) {
    const key = cacheKey(surface, url)
    if (cache.has(key) || inflight.has(key)) continue
    inflight.add(key)
    pending.set(key, { surface, url })
    queued = true
  }
  if (queued && flushTimer === null) {
    flushTimer = setTimeout(flushPending, DEBOUNCE_MS)
  }
}

export function useLinkPreviews(urls, surface = 'agent') {
  const requestedURLs = computed(() => validURLs(urls))
  const previews = computed(() =>
    requestedURLs.value
      .map((url) => cache.get(cacheKey(surface, url)))
      .filter(Boolean)
  )

  watch(
    requestedURLs,
    (nextURLs) => enqueue(surface, nextURLs),
    { immediate: true }
  )

  return { previews }
}
