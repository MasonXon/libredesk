// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { updateCurrentUserAvailability, getCurrentUser, emit } = vi.hoisted(() => ({
  updateCurrentUserAvailability: vi.fn(),
  getCurrentUser: vi.fn(),
  emit: vi.fn()
}))

vi.mock('@main/api', () => ({
  default: { updateCurrentUserAvailability, getCurrentUser }
}))
vi.mock('../composables/useEmitter', () => ({
  useEmitter: () => ({ emit })
}))

let useUserStore

beforeEach(async () => {
  vi.resetModules()
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-01-01T00:00:00Z'))
  localStorage.clear()
  updateCurrentUserAvailability.mockReset()
  getCurrentUser.mockReset()
  emit.mockReset()

  const { createPinia, setActivePinia } = await import('pinia')
  setActivePinia(createPinia())
  ;({ useUserStore } = await import('./user'))
})

afterEach(() => {
  vi.useRealTimers()
})

describe('idle availability updates', () => {
  it('backs off failed idle updates and caps the delay at five minutes', async () => {
    updateCurrentUserAvailability.mockRejectedValue(new Error('forbidden'))
    const store = useUserStore()
    const updateIdle = () => store.updateUserAvailability('online', 'idle')

    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(1)

    vi.advanceTimersByTime(30_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(1)

    vi.advanceTimersByTime(30_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(119_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(1_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(3)

    vi.advanceTimersByTime(240_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(4)

    vi.advanceTimersByTime(299_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(4)

    vi.advanceTimersByTime(1_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(5)
  })

  it('resets the failure count and delay after success', async () => {
    updateCurrentUserAvailability
      .mockRejectedValueOnce(new Error('forbidden'))
      .mockResolvedValueOnce({ data: { data: { availability_status: 'online' } } })
      .mockRejectedValueOnce(new Error('forbidden'))
      .mockRejectedValueOnce(new Error('forbidden'))
    const store = useUserStore()
    const updateIdle = () => store.updateUserAvailability('online', 'idle')

    await expect(updateIdle()).resolves.toBe(false)
    vi.advanceTimersByTime(60_000)
    await expect(updateIdle()).resolves.toBe(true)
    expect(store.user.availability_status).toBe('online')

    await expect(updateIdle()).resolves.toBe(false)
    vi.advanceTimersByTime(30_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(3)

    vi.advanceTimersByTime(30_000)
    await expect(updateIdle()).resolves.toBe(false)
    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(4)
  })

  it('merges concurrent idle updates into one request', async () => {
    let resolveUpdate
    updateCurrentUserAvailability.mockReturnValue(
      new Promise((resolve) => {
        resolveUpdate = resolve
      })
    )
    const store = useUserStore()

    const first = store.updateUserAvailability('online', 'idle')
    const second = store.updateUserAvailability('online', 'idle')

    expect(updateCurrentUserAvailability).toHaveBeenCalledOnce()
    resolveUpdate({ data: { data: { availability_status: 'online' } } })
    await expect(Promise.all([first, second])).resolves.toEqual([true, true])
  })

  it('lets manual updates run while idle updates are backed off', async () => {
    updateCurrentUserAvailability
      .mockRejectedValueOnce(new Error('forbidden'))
      .mockResolvedValueOnce({ data: { data: { availability_status: 'away_manual' } } })
    const store = useUserStore()

    await expect(store.updateUserAvailability('online', 'idle')).resolves.toBe(false)
    vi.advanceTimersByTime(30_000)
    await expect(store.updateUserAvailability('away')).resolves.toBe(true)

    expect(updateCurrentUserAvailability).toHaveBeenCalledTimes(2)
    expect(updateCurrentUserAvailability).toHaveBeenLastCalledWith({
      status: 'away_manual',
      source: 'user'
    })
  })

  it('returns false on 401 without changing the availability state', async () => {
    updateCurrentUserAvailability.mockRejectedValue({ response: { status: 401 } })
    const store = useUserStore()

    await expect(store.updateUserAvailability('online', 'idle')).resolves.toBe(false)

    expect(store.user.availability_status).toBe('offline')
  })
})
