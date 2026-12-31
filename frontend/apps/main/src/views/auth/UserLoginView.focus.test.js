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

import api from '@main/api'
import UserLoginView from './UserLoginView.vue'

let app
let host

const settle = async () => {
  for (let i = 0; i < 6; i += 1) {
    await Promise.resolve()
    await nextTick()
  }
}

const mountLogin = async ({ audience = 'agent', path = '/', query = {} } = {}) => {
  mocks.route.value = { path, query }
  mocks.settings.public_config = {
    'app.customer_portal_enabled': true,
    'auth.local_login_enabled': true,
    'app.sso_providers': []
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

const setInput = (id, value) => {
  const input = host.querySelector(`[id="${id}"]`)
  input.value = value
  input.dispatchEvent(new Event('input'))
}

const submitForm = () => {
  host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
}

const clickButton = (label) => {
  const button = [...host.querySelectorAll('button')].find(
    (candidate) => candidate.textContent.trim() === label
  )
  button.click()
}

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = null
  host = null
  for (const fn of Object.values(api)) fn.mockReset()
  mocks.push.mockReset()
  mocks.replace.mockReset()
  document.activeElement?.blur?.()
})

describe('login input focus', () => {
  it('focuses the verification code after a password login requires two-factor', async () => {
    await mountLogin({ audience: 'agent' })
    api.login.mockResolvedValue({
      data: { data: { two_factor_required: true, challenge: 'c1' } }
    })
    setInput('email', 'user@example.com')
    setInput('password', 'secret')
    submitForm()
    await settle()
    expect(document.activeElement.id).toBe('two-factor-code')
  })

  it('focuses the verification code when resuming from an OIDC challenge', async () => {
    await mountLogin({ audience: 'agent', query: { two_factor_challenge: 'c1' } })
    await settle()
    expect(document.activeElement.id).toBe('two-factor-code')
  })

  it('focuses the email field then the code field in portal email-code login', async () => {
    await mountLogin({ audience: 'portal', path: '/portal/login' })
    clickButton('Email code')
    await settle()
    expect(document.activeElement.id).toBe('portal-email')

    api.sendPortalCode.mockResolvedValue({ data: { data: {} } })
    setInput('portal-email', 'user@example.com')
    submitForm()
    await settle()
    expect(document.activeElement.id).toBe('portal-code')
  })

  it('focuses the code field after the portal email step moves to the code step', async () => {
    await mountLogin({ audience: 'portal', path: '/portal/login' })
    clickButton('Email code')
    await settle()
    api.sendPortalCode.mockResolvedValue({ data: { data: {} } })
    setInput('portal-email', 'user@example.com')
    submitForm()
    await settle()
    expect(document.activeElement.id).toBe('portal-code')
  })

  it('focuses the verification code after portal email-code login requires two-factor', async () => {
    await mountLogin({ audience: 'portal', path: '/portal/login' })
    clickButton('Email code')
    await settle()
    api.sendPortalCode.mockResolvedValue({ data: { data: {} } })
    setInput('portal-email', 'user@example.com')
    submitForm()
    await settle()
    api.verifyPortalCode.mockResolvedValue({
      data: { data: { two_factor_required: true, challenge: 'c2' } }
    })
    setInput('portal-code', '123456')
    submitForm()
    await settle()
    expect(document.activeElement.id).toBe('two-factor-code')
  })
})
