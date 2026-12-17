// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const axiosState = vi.hoisted(() => ({
  responseErrorHandler: null
}))

vi.mock('axios', () => ({
  default: {
    create: () => ({
      interceptors: {
        request: { use: vi.fn() },
        response: {
          use: (_onFulfilled, onRejected) => {
            axiosState.responseErrorHandler = onRejected
          }
        }
      }
    })
  }
}))

import { setUnauthorizedHandler } from './index'

const unauthorizedError = (config = {}) => ({
  response: { status: 401 },
  config: {
    url: '/api/v1/inboxes',
    ...config
  }
})

describe('unauthorized handler', () => {
  const handler = vi.fn()

  beforeEach(() => {
    handler.mockReset()
    setUnauthorizedHandler(handler)
  })

  afterEach(() => {
    setUnauthorizedHandler(null)
  })

  it('runs for an expired session response', async () => {
    const error = unauthorizedError()

    await expect(axiosState.responseErrorHandler(error)).rejects.toBe(error)

    expect(handler).toHaveBeenCalledOnce()
  })

  it('skips requests that opt out of the auth redirect', async () => {
    const error = unauthorizedError({ skipAuthRedirect: true })

    await expect(axiosState.responseErrorHandler(error)).rejects.toBe(error)

    expect(handler).not.toHaveBeenCalled()
  })

  it.each([
    '/api/v1/auth/login',
    '/api/v1/auth/login/2fa',
    '/api/v1/portal/login/code',
    '/api/v1/portal/login/verify',
    '/api/v1/portal/login/2fa'
  ])('skips the login endpoint %s', async (url) => {
    const error = unauthorizedError({ url })

    await expect(axiosState.responseErrorHandler(error)).rejects.toBe(error)

    expect(handler).not.toHaveBeenCalled()
  })
})
