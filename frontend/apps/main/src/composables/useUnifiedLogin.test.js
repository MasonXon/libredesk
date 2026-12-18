import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { useUnifiedLogin } from './useUnifiedLogin'

vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error.message })
}))

afterEach(() => {
  vi.unstubAllGlobals()
})

const i18n = {
  t: (key, values) => (values ? `${key}:${values.email || ''}` : key),
  te: () => false
}

function makeLogin ({ query = {}, path = '/login', audience = 'agent', api = {} } = {}) {
  const router = {
    currentRoute: { value: { path, query } },
    push: vi.fn(),
    replace: vi.fn()
  }
  const portalStore = {
    fetchSession: vi.fn().mockResolvedValue(true),
    resetTickets: vi.fn(),
    user: null,
    setTwoFactorDeadline: vi.fn(),
    clearTwoFactorDeadline: vi.fn()
  }
  const userStore = { setCurrentUser: vi.fn() }
  const appSettingsStore = { fetchSettings: vi.fn() }
  const passwordForm = ref({ email: '', password: '' })
  const login = useUnifiedLogin({
    audience,
    api,
    router,
    portalStore,
    userStore,
    appSettingsStore,
    t: i18n.t,
    te: i18n.te,
    passwordForm,
    onFailure: vi.fn()
  })
  return { login, router, portalStore, userStore, appSettingsStore, passwordForm }
}

describe('useUnifiedLogin', () => {
  it('defaults to password login', () => {
    const { login } = makeLogin()
    expect(login.loginMode.value).toBe('password')
  })

  it('defaults to password login for the portal audience too', () => {
    const { login } = makeLogin({ audience: 'portal' })
    expect(login.loginMode.value).toBe('password')
  })

  it('sends a customer with a password to the portal', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { id: 7, type: 'contact', email: 'jane@example.com' } }
      })
    }
    const { login, router, userStore } = makeLogin({ audience: 'portal', api })

    await login.loginWithPassword({ email: 'jane@example.com', password: 'secret' })

    expect(api.login).toHaveBeenCalledWith({
      email: 'jane@example.com',
      password: 'secret',
      audience: 'portal'
    })
    expect(userStore.setCurrentUser).not.toHaveBeenCalled()
    expect(router.push).toHaveBeenCalledWith('/portal')
  })

  it('returns a customer to the portal deep link in next', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { id: 7, type: 'contact', email: 'jane@example.com' } }
      })
    }
    const { login, router } = makeLogin({
      audience: 'portal',
      api,
      query: { next: '/portal/tickets/123' }
    })

    await login.loginWithPassword({ email: 'jane@example.com', password: 'secret' })

    expect(router.push).toHaveBeenCalledWith('/portal/tickets/123')
  })

  it('ignores non-portal next targets for customers', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { id: 7, type: 'contact', email: 'jane@example.com' } }
      })
    }
    const { login, router } = makeLogin({
      audience: 'portal',
      api,
      query: { next: '/admin/general' }
    })

    await login.loginWithPassword({ email: 'jane@example.com', password: 'secret' })

    expect(router.push).toHaveBeenCalledWith('/portal')
  })

  it('sends an agent to the inbox and honours next', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { id: 1, type: 'agent', email: 'agent@example.com' } }
      })
    }
    const { login, router, userStore, appSettingsStore } = makeLogin({
      api,
      query: { next: '/inboxes/all' }
    })

    await login.loginWithPassword({ email: 'agent@example.com', password: 'secret' })

    expect(api.login).toHaveBeenCalledWith({
      email: 'agent@example.com',
      password: 'secret',
      audience: 'agent'
    })
    expect(userStore.setCurrentUser).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }))
    expect(appSettingsStore.fetchSettings).toHaveBeenCalledWith('general')
    expect(router.push).toHaveBeenCalledWith('/inboxes/all')
  })

  it('switches to the code flow and verifies a contact session', async () => {
    const api = {
      sendPortalCode: vi.fn().mockResolvedValue({}),
      verifyPortalCode: vi.fn().mockResolvedValue({
        data: { data: { user: { id: 9, type: 'contact' }, redirect_to: '/portal/tickets' } }
      })
    }
    const { login, router, passwordForm } = makeLogin({ api })
    passwordForm.value.email = 'jane@example.com'

    login.switchMode('code')
    expect(login.loginMode.value).toBe('code')
    expect(login.otpForm.value.email).toBe('jane@example.com')

    await login.sendCodeAction()
    expect(api.sendPortalCode).toHaveBeenCalledWith({
      email: 'jane@example.com',
      return: ''
    })
    expect(login.codeStep.value).toBe('code')
    expect(login.infoMessage.value).toContain('jane@example.com')

    login.otpForm.value.code = '123456'
    await login.verifyCodeAction()
    expect(api.verifyPortalCode).toHaveBeenCalledWith({
      email: 'jane@example.com',
      code: '123456',
      return: ''
    })
    expect(router.push).toHaveBeenCalledWith('/portal/tickets')
  })

  it('asks for a second factor before completing a password login', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { two_factor_required: true, challenge: 'chal-1' } }
      }),
      verifyLogin2FA: vi.fn().mockResolvedValue({
        data: { data: { id: 1, type: 'agent', email: 'agent@example.com' } }
      })
    }
    const { login, router, userStore } = makeLogin({ api })

    await login.loginWithPassword({ email: 'agent@example.com', password: 'secret' })

    expect(login.twoFactor.value).toEqual({ challenge: 'chal-1', mode: 'password', userType: 'contact' })
    expect(userStore.setCurrentUser).not.toHaveBeenCalled()

    login.twoFactorCode.value = '123456'
    await login.verifyTwoFactorAction()

    expect(api.verifyLogin2FA).toHaveBeenCalledWith({ challenge: 'chal-1', code: '123456' })
    expect(userStore.setCurrentUser).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }))
    expect(router.push).toHaveBeenCalledWith({ name: 'inboxes' })
  })

  it('falls back to a browser navigation when the post-2FA route fails', async () => {
    vi.stubGlobal('window', { location: { assign: vi.fn() } })
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { two_factor_required: true, challenge: 'chal-1' } }
      }),
      verifyLogin2FA: vi.fn().mockResolvedValue({
        data: { data: { id: 1, type: 'agent', email: 'agent@example.com' } }
      })
    }
    const { login, router } = makeLogin({ api })
    router.push.mockRejectedValue(new Error('Failed to fetch dynamically imported module'))

    await login.loginWithPassword({ email: 'agent@example.com', password: 'secret' })
    login.twoFactorCode.value = '123456'
    await login.verifyTwoFactorAction()

    expect(window.location.assign).toHaveBeenCalledWith('/inboxes/assigned')
    expect(login.errorMessage.value).toBe('')
  })

  it('asks for a second factor after the emailed login code', async () => {
    const api = {
      sendPortalCode: vi.fn().mockResolvedValue({}),
      verifyPortalCode: vi.fn().mockResolvedValue({
        data: { data: { two_factor_required: true, challenge: 'chal-2', user_type: 'contact' } }
      }),
      verifyPortalLogin2FA: vi.fn().mockResolvedValue({
        data: { data: { user: { id: 9, type: 'contact' }, redirect_to: '/portal/tickets' } }
      })
    }
    const { login, router } = makeLogin({ api })
    login.switchMode('code')
    login.otpForm.value.email = 'jane@example.com'
    login.otpForm.value.code = '123456'

    await login.verifyCodeAction()
    expect(login.twoFactor.value).toEqual({ challenge: 'chal-2', mode: 'code', userType: 'contact' })
    expect(router.push).not.toHaveBeenCalled()

    login.twoFactorCode.value = '654321'
    await login.verifyTwoFactorAction()

    expect(api.verifyPortalLogin2FA).toHaveBeenCalledWith({ challenge: 'chal-2', code: '654321' })
    expect(router.push).toHaveBeenCalledWith('/portal/tickets')
  })

  it('resumes an OIDC agent challenge from the query and keeps next', async () => {
    const api = {
      verifyLogin2FA: vi.fn().mockResolvedValue({
        data: { data: { id: 1, type: 'agent', email: 'agent@example.com' } }
      }),
      verifyPortalLogin2FA: vi.fn()
    }
    const { login, router, userStore } = makeLogin({
      api,
      path: '/portal/login',
      query: { two_factor_challenge: 'chal-oidc', next: '/inboxes/all' }
    })

    login.resumeTwoFactorFromQuery()

    expect(login.twoFactor.value).toEqual({
      challenge: 'chal-oidc',
      mode: 'password',
      userType: 'agent'
    })
    expect(router.replace).toHaveBeenCalledWith({ query: { next: '/inboxes/all' } })

    login.twoFactorCode.value = '123456'
    await login.verifyTwoFactorAction()

    expect(api.verifyLogin2FA).toHaveBeenCalledWith({ challenge: 'chal-oidc', code: '123456' })
    expect(api.verifyPortalLogin2FA).not.toHaveBeenCalled()
    expect(userStore.setCurrentUser).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }))
    expect(router.push).toHaveBeenCalledWith('/inboxes/all')
  })

  it('resumes a portal challenge from the query', async () => {
    const api = {
      verifyPortalLogin2FA: vi.fn().mockResolvedValue({
        data: { data: { user: { id: 9, type: 'contact' }, redirect_to: '/portal/tickets' } }
      }),
      verifyLogin2FA: vi.fn()
    }
    const { login, router } = makeLogin({
      api,
      audience: 'portal',
      path: '/',
      query: { two_factor_challenge: 'chal-portal' }
    })

    login.resumeTwoFactorFromQuery()

    expect(login.twoFactor.value).toEqual({
      challenge: 'chal-portal',
      mode: 'code',
      userType: 'contact'
    })
    expect(router.replace).toHaveBeenCalledWith({ query: {} })

    login.twoFactorCode.value = '654321'
    await login.verifyTwoFactorAction()

    expect(api.verifyPortalLogin2FA).toHaveBeenCalledWith({ challenge: 'chal-portal', code: '654321' })
    expect(api.verifyLogin2FA).not.toHaveBeenCalled()
    expect(router.push).toHaveBeenCalledWith('/portal/tickets')
  })

  it('uses the audience, not the path, for invalid credentials', async () => {
    const invalidCredentials = {
      response: { data: { error_type: 'InputException' } },
      message: 'input error'
    }
    const portal = makeLogin({
      audience: 'portal',
      path: '/',
      api: { login: vi.fn().mockRejectedValue(invalidCredentials) }
    })
    await portal.login.loginWithPassword({ email: 'jane@example.com', password: 'wrong' })
    expect(portal.login.errorMessage.value).toBe('user.invalidEmailPassword')

    const agent = makeLogin({
      audience: 'agent',
      path: '/portal/login',
      api: { login: vi.fn().mockRejectedValue(invalidCredentials) }
    })
    await agent.login.loginWithPassword({ email: 'agent@example.com', password: 'wrong' })
    expect(agent.login.errorMessage.value).toBe('input error')
  })

  it('completes an agent emailed-code login through the agent 2FA API', async () => {
    const api = {
      sendPortalCode: vi.fn().mockResolvedValue({}),
      verifyPortalCode: vi.fn().mockResolvedValue({
        data: { data: { two_factor_required: true, challenge: 'chal-agent', user_type: 'agent' } }
      }),
      verifyPortalLogin2FA: vi.fn(),
      verifyLogin2FA: vi.fn().mockResolvedValue({
        data: { data: { id: 1, type: 'agent', email: 'agent@example.com' } }
      })
    }
    const { login, router, userStore } = makeLogin({ api })
    login.switchMode('code')
    login.otpForm.value.email = 'agent@example.com'
    login.otpForm.value.code = '123456'

    await login.verifyCodeAction()
    expect(login.twoFactor.value).toEqual({ challenge: 'chal-agent', mode: 'code', userType: 'agent' })
    expect(api.verifyPortalLogin2FA).not.toHaveBeenCalled()
    expect(router.push).not.toHaveBeenCalled()

    login.twoFactorCode.value = '654321'
    await login.verifyTwoFactorAction()

    expect(api.verifyLogin2FA).toHaveBeenCalledWith({ challenge: 'chal-agent', code: '654321' })
    expect(api.verifyPortalLogin2FA).not.toHaveBeenCalled()
    expect(userStore.setCurrentUser).toHaveBeenCalledWith(expect.objectContaining({ id: 1, type: 'agent' }))
    expect(router.push).toHaveBeenCalledWith({ name: 'inboxes' })
  })

  it('routes a forced agent to the profile setup page without completing login', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { two_factor_setup_required: true, redirect_to: '/inboxes/all' } }
      })
    }
    const { login, router, userStore, portalStore } = makeLogin({ api })

    await login.loginWithPassword({ email: 'agent@example.com', password: 'secret' })

    expect(router.push).toHaveBeenCalledWith('/account/profile?setup2fa=1&next=%2Finboxes%2Fall')
    expect(userStore.setCurrentUser).not.toHaveBeenCalled()
    expect(portalStore.fetchSession).toHaveBeenCalledWith(true)
  })

  it('routes a forced portal contact to the portal profile setup page', async () => {
    const api = {
      sendPortalCode: vi.fn().mockResolvedValue({}),
      verifyPortalCode: vi.fn().mockResolvedValue({
        data: { data: { two_factor_setup_required: true, redirect_to: '/portal/tickets/9' } }
      })
    }
    const { login, router, portalStore } = makeLogin({ api })
    portalStore.user = { type: 'contact' }
    login.switchMode('code')
    login.otpForm.value.email = 'jane@example.com'
    login.otpForm.value.code = '123456'

    await login.verifyCodeAction()

    expect(router.push).toHaveBeenCalledWith('/portal/account/profile?setup2fa=1&next=%2Fportal%2Ftickets%2F9')
    expect(portalStore.fetchSession).toHaveBeenCalledWith(true)
  })

  it('routes a contact using password login to the portal setup page', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: { data: { two_factor_setup_required: true, redirect_to: '/portal/tickets/9' } }
      })
    }
    const { login, router, portalStore } = makeLogin({ api })
    portalStore.fetchSession.mockImplementation(async () => {
      portalStore.user = { type: 'contact' }
      return true
    })

    await login.loginWithPassword({ email: 'jane@example.com', password: 'secret' })

    expect(router.push).toHaveBeenCalledWith('/portal/account/profile?setup2fa=1&next=%2Fportal%2Ftickets%2F9')
  })

  it('finishes a grace login and leaves the user on the normal route', async () => {
    const api = {
      login: vi.fn().mockResolvedValue({
        data: {
          data: {
            user: { id: 1, type: 'agent', email: 'agent@example.com' },
            two_factor_grace: true,
            deadline: Math.floor(Date.now() / 1000) + 48 * 3600
          }
        }
      })
    }
    const { login, router, userStore, portalStore } = makeLogin({ api })

    await login.loginWithPassword({ email: 'agent@example.com', password: 'secret' })

    expect(userStore.setCurrentUser).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }))
    expect(router.push).toHaveBeenCalledWith({ name: 'inboxes' })
    expect(portalStore.setTwoFactorDeadline).toHaveBeenCalled()
  })

  it('reports login failures', async () => {
    const api = { login: vi.fn().mockRejectedValue(new Error('invalid credentials')) }
    const { login } = makeLogin({ api })

    await login.loginWithPassword({ email: 'jane@example.com', password: 'wrong' })

    expect(login.errorMessage.value).toBe('invalid credentials')
  })
})
