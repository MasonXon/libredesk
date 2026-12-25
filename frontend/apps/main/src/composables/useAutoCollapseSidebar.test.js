import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const mocks = vi.hoisted(() => ({
  storageKey: null,
  storageDefault: undefined,
  mediaQuery: null,
  storedSidebarOpen: null,
  isMedium: null
}))

vi.mock('@vueuse/core', async () => {
  const { ref: createRef } = await import('vue')
  mocks.storedSidebarOpen = createRef(false)
  mocks.isMedium = createRef(false)
  return {
    useStorage: (key, defaultValue) => {
      mocks.storageKey = key
      mocks.storageDefault = defaultValue
      return mocks.storedSidebarOpen
    },
    useMediaQuery: (query) => {
      mocks.mediaQuery = query
      return mocks.isMedium
    }
  }
})

import {
  SIDEBAR_AUTO_COLLAPSE_QUERY,
  SIDEBAR_STORAGE_KEY,
  useAutoCollapseSidebar
} from './useAutoCollapseSidebar'

const setup = ({ stored = false, medium = false } = {}) => {
  mocks.storedSidebarOpen = ref(stored)
  mocks.isMedium = ref(medium)
  return useAutoCollapseSidebar()
}

describe('useAutoCollapseSidebar', () => {
  it('uses the shared storage key, medium-width query, and collapsed default', () => {
    const { open } = setup()

    expect(SIDEBAR_STORAGE_KEY).toBe('mainSidebarOpen')
    expect(SIDEBAR_AUTO_COLLAPSE_QUERY).toBe('(min-width: 1024px) and (max-width: 1279.98px)')
    expect(mocks.storageKey).toBe('mainSidebarOpen')
    expect(mocks.storageDefault).toBe(false)
    expect(mocks.mediaQuery).toBe('(min-width: 1024px) and (max-width: 1279.98px)')
    expect(open.value).toBe(false)
  })

  it('uses and updates the stored preference on wide viewports', () => {
    const { open, setOpen } = setup({ stored: false, medium: false })

    expect(open.value).toBe(false)
    setOpen(true)
    expect(open.value).toBe(true)
    expect(mocks.storedSidebarOpen.value).toBe(true)

    setOpen(false)
    expect(open.value).toBe(false)
    expect(mocks.storedSidebarOpen.value).toBe(false)
  })

  it('auto-collapses in medium viewports even when the stored preference is open', () => {
    const { open } = setup({ stored: true, medium: true })

    expect(open.value).toBe(false)
  })

  it('keeps a medium-width override in memory and clears it after leaving the breakpoint', () => {
    const { open, setOpen } = setup({ stored: false, medium: true })

    setOpen(true)
    expect(open.value).toBe(true)
    expect(mocks.storedSidebarOpen.value).toBe(false)

    mocks.isMedium.value = false
    expect(open.value).toBe(false)
    expect(mocks.storedSidebarOpen.value).toBe(false)

    mocks.isMedium.value = true
    expect(open.value).toBe(false)
  })

  it('restores an open wide preference after a medium-width override', () => {
    const { open, setOpen } = setup({ stored: true, medium: true })

    expect(open.value).toBe(false)
    setOpen(true)
    expect(open.value).toBe(true)
    expect(mocks.storedSidebarOpen.value).toBe(true)
    setOpen(false)
    expect(open.value).toBe(false)
    expect(mocks.storedSidebarOpen.value).toBe(true)

    mocks.isMedium.value = false
    expect(open.value).toBe(true)
  })

  it('toggles repeatedly inside the medium breakpoint', () => {
    const { open, setOpen } = setup({ medium: true })

    setOpen(true)
    expect(open.value).toBe(true)
    setOpen(false)
    expect(open.value).toBe(false)
  })

  it('clears the override synchronously when the breakpoint changes twice in one tick', () => {
    const { open, setOpen } = setup({ medium: true })

    setOpen(true)
    expect(open.value).toBe(true)

    mocks.isMedium.value = false
    mocks.isMedium.value = true
    expect(open.value).toBe(false)
  })
})
