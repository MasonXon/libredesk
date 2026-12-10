// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const { getCurrentUser } = vi.hoisted(() => ({ getCurrentUser: vi.fn() }))
vi.mock('../api', () => ({ default: { getCurrentUser } }))

import { emitter } from '../emitter'
import { useUserStore } from '../stores/user'
import { useEmitter } from './useEmitter'

describe('useEmitter', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('returns the shared emitter without a component instance', () => {
    expect(useEmitter()).toBe(emitter)
  })

  it('lets a store created without a component instance use the shared emitter to fetch the user', async () => {
    const userData = { id: 7, first_name: 'Test', permissions: [] }
    getCurrentUser.mockResolvedValue({ data: { data: userData } })
    const emitSpy = vi.spyOn(emitter, 'emit')

    const userStore = useUserStore()
    expect(useEmitter()).toBe(emitter)

    await userStore.getCurrentUser()

    expect(getCurrentUser).toHaveBeenCalledTimes(1)
    expect(userStore.userID).toBe(userData.id)
    expect(emitSpy).not.toHaveBeenCalled()
    emitSpy.mockRestore()
  })
})
