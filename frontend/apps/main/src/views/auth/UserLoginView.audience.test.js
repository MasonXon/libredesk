// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, inject, nextTick, provide } from 'vue'

const mocks = vi.hoisted(() => ({
  route: { value: { path: '/', query: {} } },
  push: vi.fn(),
  replace: vi.fn(),
  settings: {
    public_config: {},
    fetchSettings: vi.fn()
  },
  portalStore: {
    fetchSession: vi.fn().mockResolvedValue(true),
    resetTickets: vi.fn(),
    user: null,
    setTwoFactorDeadline: vi.fn(),
    clearTwoFactorDeadline: vi.fn()
  }
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({
    currentRoute: mocks.route,
    push: mocks.push,
    replace: mocks.replace
  })
}))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key, params) => (params?.name ? `${params.name} ${key}` : key)
  })
}))
vi.mock('@main/api', () => ({
  default: {
    login: vi.fn(),
    verifyLogin2FA: vi.fn(),
    verifyPortalLogin2FA: vi.fn(),
    sendPortalCode: vi.fn(),
    verifyPortalCode: vi.fn()
  }
}))
vi.mock('@main/stores/appSettings', () => ({
  useAppSettingsStore: () => mocks.settings
}))
vi.mock('@main/stores/portal', () => ({
  usePortalStore: () => mocks.portalStore
}))
vi.mock('@main/stores/user', () => ({
  useUserStore: () => ({ setCurrentUser: vi.fn() })
}))
vi.mock('@main/composables/useEmitter', () => ({
  useEmitter: () => ({ emit: vi.fn() })
}))
vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error.message })
}))
vi.mock('@shared-ui/utils/string', () => ({
  validateEmail: (value) => value.includes('@')
}))
vi.mock('@shared-ui/utils/brand', () => ({
  resolveBrandName: () => 'Brand'
}))
vi.mock('@/utils/temporary-class', () => ({
  applyTemporaryClass: vi.fn()
}))
vi.mock('@/layouts/auth/AuthLayout.vue', () => ({
  default: {
    setup: (_, { slots }) => () => h('div', slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/card', () => ({
  Card: {
    setup: (_, { attrs, slots }) => () => h('div', attrs, slots.default?.())
  },
  CardContent: {
    setup: (_, { attrs, slots }) => () => h('div', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/error', () => ({
  Error: {
    props: ['errorMessage'],
    setup: (props) => () => h('div', props.errorMessage)
  }
}))
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: {
    setup: (_, { attrs, slots }) => () => h('button', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/input', () => ({
  Input: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    setup: (props, { attrs, emit }) =>
      () =>
        h('input', {
          ...attrs,
          value: props.modelValue,
          onInput: (event) => emit('update:modelValue', event.target.value)
        })
  }
}))
vi.mock('@shared-ui/components/ui/label', () => ({
  Label: {
    setup: (_, { attrs, slots }) => () => h('label', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/tabs', () => ({
  Tabs: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    setup: (_, { attrs, emit, slots }) => {
      provide('tabsContext', { select: (value) => emit('update:modelValue', value) })
      return () => h('div', attrs, slots.default?.())
    }
  },
  TabsList: {
    setup: (_, { attrs, slots }) => () => h('div', attrs, slots.default?.())
  },
  TabsTrigger: {
    props: ['value'],
    setup: (props, { attrs, slots }) => {
      const tabs = inject('tabsContext')
      return () =>
        h(
          'button',
          {
            ...attrs,
            type: 'button',
            onClick: () => tabs.select(props.value)
          },
          slots.default?.()
        )
    }
  }
}))
vi.mock('lucide-vue-next', () => ({
  Eye: { setup: () => () => h('span') },
  EyeOff: { setup: () => () => h('span') }
}))

import UserLoginView, {
  loginRouteForAudience,
  oidcLoginURL
} from './UserLoginView.vue'

let app
let host

const mountLogin = async ({ audience = 'agent', path = '/', query = {}, providers = [] } = {}) => {
  mocks.route.value = { path, query }
  mocks.settings.public_config = {
    'app.customer_portal_enabled': true,
    'auth.local_login_enabled': true,
    'app.sso_providers': providers
  }
  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({ render: () => h(UserLoginView, { audience }) })
  app.component('router-link', {
    setup: (_, { slots }) => () => h('a', slots.default?.())
  })
  app.mount(host)
  await nextTick()
}

afterEach(() => {
  app?.unmount()
  host?.remove()
  mocks.push.mockClear()
  mocks.replace.mockClear()
})

describe('login audience navigation', () => {
  it('routes tabs to the role login page with only a valid next', () => {
    expect(
      loginRouteForAudience('portal', {
        next: '/portal/tickets/1',
        error: 'oidc_login_failed',
        two_factor_challenge: 'challenge'
      })
    ).toEqual({ path: '/portal/login', query: { next: '/portal/tickets/1' } })
    expect(loginRouteForAudience('portal', { next: '/inboxes/all' })).toEqual({
      path: '/portal/login',
      query: {}
    })
    expect(
      loginRouteForAudience('agent', {
        next: '/inboxes/all',
        error: 'oidc_login_failed',
        two_factor_challenge: 'challenge'
      })
    ).toEqual({ path: '/', query: { next: '/inboxes/all' } })
    expect(loginRouteForAudience('agent', { next: '/portal/tickets/1' })).toEqual({
      path: '/',
      query: {}
    })
  })

  it('selects the OIDC endpoint from the audience', () => {
    expect(oidcLoginURL('agent', 5, { next: '/inboxes/all' })).toBe(
      '/api/v1/oidc/5/login?next=%2Finboxes%2Fall'
    )
    expect(oidcLoginURL('agent', 5)).toBe('/api/v1/oidc/5/login')
    expect(oidcLoginURL('portal', 5, { next: '/portal/tickets/1' })).toBe(
      '/portal/oidc/5/login?return=%2Fportal%2Ftickets%2F1'
    )
    expect(oidcLoginURL('portal', 5, { next: '/inboxes/all' })).toBe(
      '/portal/oidc/5/login?return=%2Fportal'
    )
  })

  it('switches tabs through the router', async () => {
    await mountLogin({ audience: 'agent' })
    const customerTab = [...host.querySelectorAll('button')].find((button) =>
      button.textContent.includes('auth.customerTab')
    )
    customerTab.click()
    await nextTick()
    expect(mocks.push).toHaveBeenCalledWith({ path: '/portal/login', query: {} })
  })

  it('shows every enabled provider on the agent tab', async () => {
    await mountLogin({
      audience: 'agent',
      providers: [
        { id: 1, name: 'Both', enabled_for_portal: true },
        { id: 2, name: 'Agent only', enabled_for_portal: false },
        { id: 3, name: 'Disabled', disabled: true, enabled_for_portal: true }
      ]
    })
    const bothButton = [...host.querySelectorAll('button')].find((button) =>
      button.textContent.includes('Both')
    )
    expect(bothButton.textContent).toContain('Both')
    expect(bothButton.textContent).toContain('auth.ssoButtonAgent')
    expect(bothButton.textContent).not.toContain('auth.ssoButtonCustomer')
    expect(host.textContent).toContain('Both')
    expect(host.textContent).toContain('Agent only')
    expect(host.textContent).not.toContain('Disabled')
  })

  it('shows only portal providers on the customer tab', async () => {
    await mountLogin({
      audience: 'portal',
      path: '/portal/login',
      providers: [
        { id: 1, name: 'Both', enabled_for_portal: true },
        { id: 2, name: 'Agent only', enabled_for_portal: false },
        { id: 3, name: 'Disabled', disabled: true, enabled_for_portal: true }
      ]
    })
    const bothButton = [...host.querySelectorAll('button')].find((button) =>
      button.textContent.includes('Both')
    )
    expect(bothButton.textContent).toContain('Both')
    expect(bothButton.textContent).toContain('auth.ssoButtonCustomer')
    expect(bothButton.textContent).not.toContain('auth.ssoButtonAgent')
    expect(host.textContent).toContain('Both')
    expect(host.textContent).not.toContain('Agent only')
    expect(host.textContent).not.toContain('Disabled')
  })

  it('shows the portal copy for an unverified portal SSO email', async () => {
    await mountLogin({
      audience: 'portal',
      path: '/portal/login',
      query: { error: 'oidc_email_unverified' }
    })
    expect(host.textContent).toContain('portal.oidcEmailUnverified')
    expect(host.textContent).not.toContain('auth.oidcLoginFailed')
    expect(mocks.replace).toHaveBeenCalledWith({ query: {} })
  })

  it('keeps the agent copy for an unverified agent SSO email', async () => {
    await mountLogin({
      audience: 'agent',
      query: { error: 'oidc_email_not_verified' }
    })
    expect(host.textContent).toContain('auth.oidcEmailNotVerified')
  })
})
