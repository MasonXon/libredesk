// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const axiosState = vi.hoisted(() => ({
  responseErrorHandler: null,
  requestHandler: null,
  get: vi.fn(),
  request: vi.fn()
}))

vi.mock('axios', () => ({
  default: {
    create: () => ({
      interceptors: {
        request: {
          use: (onFulfilled) => {
            axiosState.requestHandler = onFulfilled
          }
        },
        response: {
          use: (_onFulfilled, onRejected) => {
            axiosState.responseErrorHandler = onRejected
          }
        }
      },
      get: axiosState.get,
      request: axiosState.request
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

beforeEach(() => {
  axiosState.get.mockReset()
  axiosState.request.mockReset()
  axiosState.get.mockResolvedValue({ data: { data: true } })
  axiosState.request.mockResolvedValue({ data: { data: true } })
  document.cookie = 'csrf_token=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/'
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

describe('csrf token refresh', () => {
  const csrfRejection = (config = {}) => ({
    response: { status: 403, data: { data: { code: 'csrf_token_mismatch' } } },
    config: {
      url: '/api/v1/agents/me/availability',
      method: 'put',
      ...config
    }
  })

  it('refreshes the token and retries a mutation once', async () => {
    const config = {
      url: '/api/v1/agents/me/availability',
      method: 'put',
      data: { status: 'online' },
      headers: { 'Content-Type': 'application/json' }
    }
    const error = csrfRejection(config)
    const retryConfig = error.config

    await expect(axiosState.responseErrorHandler(error)).resolves.toEqual({ data: { data: true } })

    expect(axiosState.get).toHaveBeenCalledOnce()
    expect(axiosState.get).toHaveBeenCalledWith('/api/v1/auth/csrf', {
      skipAuthRedirect: true,
      skipTwoFactorRedirect: true,
      skipCsrfRetry: true
    })
    expect(axiosState.request).toHaveBeenCalledOnce()
    expect(axiosState.request).toHaveBeenCalledWith(retryConfig)
    expect(retryConfig._csrfRetry).toBe(true)
  })

  it('retries with the token supplied by the request interceptor after refresh', async () => {
    const error = csrfRejection({
      headers: {
        'Content-Type': 'application/json',
        'X-CSRFTOKEN': 'stale'
      }
    })
    document.cookie = 'csrf_token=stale; path=/'
    axiosState.requestHandler(error.config)
    axiosState.get.mockImplementation(async () => {
      document.cookie = 'csrf_token=fresh; path=/'
      return { data: { data: true } }
    })
    axiosState.request.mockImplementation(async (config) => {
      axiosState.requestHandler(config)
      return { data: { data: true } }
    })

    await expect(axiosState.responseErrorHandler(error)).resolves.toEqual({ data: { data: true } })

    expect(error.config.headers['X-CSRFTOKEN']).toBe('fresh')
    expect(axiosState.request).toHaveBeenCalledWith(error.config)
  })

  it('keeps an already serialized urlencoded body on retry', async () => {
    const config = {
      url: '/api/v1/settings/general',
      method: 'post',
      data: { status: 'online' },
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' }
    }
    axiosState.requestHandler(config)
    const body = config.data
    expect(body).toBe('status=online')
    axiosState.request.mockImplementation(async (retryConfig) => {
      axiosState.requestHandler(retryConfig)
      return { data: { data: true } }
    })
    const error = csrfRejection(config)

    await expect(axiosState.responseErrorHandler(error)).resolves.toEqual({ data: { data: true } })

    expect(error.config.data).toBe(body)
  })

  it('does not refresh again when the retried request is rejected', async () => {
    const retryError = csrfRejection({ _csrfRetry: true })
    axiosState.request.mockImplementation(() => axiosState.responseErrorHandler(retryError))

    await expect(axiosState.responseErrorHandler(csrfRejection())).rejects.toBe(retryError)

    expect(axiosState.get).toHaveBeenCalledOnce()
    expect(axiosState.request).toHaveBeenCalledOnce()
  })

  it.each([
    {
      name: 'permission rejection',
      error: {
        response: { status: 403, data: { data: null } },
        config: { url: '/api/v1/settings/general', method: 'put' }
      }
    },
    {
      name: 'two-factor rejection',
      error: {
        response: { status: 403, data: { data: { code: 'two_factor_setup_required' } } },
        config: { url: '/api/v1/settings/general', method: 'put', skipTwoFactorRedirect: true }
      }
    },
    {
      name: 'GET CSRF rejection',
      error: csrfRejection({ url: '/api/v1/settings/general', method: 'get' })
    },
    {
      name: 'CSRF rejection that opts out',
      error: csrfRejection({
        url: '/api/v1/settings/general',
        method: 'put',
        skipCsrfRetry: true
      })
    }
  ])('does not retry a $name', async ({ error }) => {
    await expect(axiosState.responseErrorHandler(error)).rejects.toBe(error)

    expect(axiosState.get).not.toHaveBeenCalled()
    expect(axiosState.request).not.toHaveBeenCalled()
  })

  it('shares one refresh across concurrent rejections', async () => {
    let resolveRefresh
    axiosState.get.mockReturnValue(
      new Promise((resolve) => {
        resolveRefresh = resolve
      })
    )
    const first = axiosState.responseErrorHandler(csrfRejection({ url: '/api/v1/one' }))
    const second = axiosState.responseErrorHandler(csrfRejection({ url: '/api/v1/two' }))

    expect(axiosState.get).toHaveBeenCalledOnce()
    resolveRefresh({ data: { data: true } })

    await expect(Promise.all([first, second])).resolves.toEqual([
      { data: { data: true } },
      { data: { data: true } }
    ])
    expect(axiosState.request).toHaveBeenCalledTimes(2)
  })

  it('rejects the original error when the refresh fails', async () => {
    axiosState.get.mockRejectedValue(new Error('refresh failed'))
    const error = csrfRejection()

    await expect(axiosState.responseErrorHandler(error)).rejects.toBe(error)

    expect(axiosState.request).not.toHaveBeenCalled()
  })
})

describe('csrf request header', () => {
  it('uses the current cookie token and removes a stale header', () => {
    document.cookie = 'csrf_token=fresh; path=/'
    const request = {
      method: 'put',
      headers: { 'X-CSRFTOKEN': 'stale', 'Content-Type': 'application/json' }
    }

    axiosState.requestHandler(request)

    expect(request.headers['X-CSRFTOKEN']).toBe('fresh')

    document.cookie = 'csrf_token=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/'
    request.headers['X-CSRFTOKEN'] = 'stale'
    axiosState.requestHandler(request)

    expect(request.headers['X-CSRFTOKEN']).toBeUndefined()
  })
})
