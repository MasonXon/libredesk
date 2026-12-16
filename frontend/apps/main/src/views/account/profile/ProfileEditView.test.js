// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'

const mocks = vi.hoisted(() => ({
  route: { path: '/portal/account/profile', query: {} },
  push: vi.fn(),
  setupPortal2FA: vi.fn(),
  enablePortal2FA: vi.fn(),
  setupAgent2FA: vi.fn(),
  enableAgent2FA: vi.fn(),
  fetchSession: vi.fn(),
  getCurrentUser: vi.fn(),
  emit: vi.fn(),
  portalStore: {
    isContact: true,
    user: { totp_enabled: false, first_name: 'Jane', last_name: 'Doe' },
    email: 'jane@example.com',
    setUser: vi.fn(),
    fetchSession: vi.fn(),
    clearTwoFactorDeadline: vi.fn()
  },
  userStore: {
    user: { totp_enabled: false },
    email: 'agent@example.com',
    avatar: '',
    getInitials: '',
    setCurrentUser: vi.fn(),
    getCurrentUser: vi.fn()
  }
}))

vi.mock('vue-router', () => ({
  useRoute: () => mocks.route,
  useRouter: () => ({ push: mocks.push })
}))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key) => key, locale: ref('en') })
}))
vi.mock('../../../stores/user', () => ({ useUserStore: () => mocks.userStore }))
vi.mock('../../../stores/portal', () => ({ usePortalStore: () => mocks.portalStore }))
vi.mock('../../../api', () => ({
  default: {
    setupPortal2FA: mocks.setupPortal2FA,
    enablePortal2FA: mocks.enablePortal2FA,
    setupAgent2FA: mocks.setupAgent2FA,
    enableAgent2FA: mocks.enableAgent2FA
  }
}))
vi.mock('../../../composables/useEmitter', () => ({ useEmitter: () => ({ emit: mocks.emit }) }))
vi.mock('@shared-ui/utils/http.js', () => ({ handleHTTPError: (error) => error }))
vi.mock('@shared-ui/utils/string', () => ({ isSurnameFirst: () => false }))
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: {
    setup: (_, { attrs, slots }) => () => h('button', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/input', () => ({
  Input: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    setup: (props, { attrs, emit }) => () =>
      h('input', {
        ...attrs,
        value: props.modelValue,
        onInput: (event) => emit('update:modelValue', event.target.value)
      })
  }
}))
vi.mock('@shared-ui/components/ui/label', () => ({
  Label: { setup: (_, { attrs, slots }) => () => h('label', attrs, slots.default?.()) }
}))
vi.mock('@shared-ui/components/ui/avatar', () => ({
  AvatarUpload: { setup: () => () => h('div') }
}))

import ProfileEditView from './ProfileEditView.vue'

let app
let root

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.clearAllMocks()
})

beforeEach(() => {
  mocks.route.path = '/portal/account/profile'
  mocks.route.query = {}
  mocks.portalStore.isContact = true
  mocks.portalStore.user.totp_enabled = false
  mocks.userStore.user.totp_enabled = false
})

const mount = async () => {
  root = document.createElement('div')
  document.body.append(root)
  app = createApp(ProfileEditView)
  app.config.globalProperties.$t = (key) => key
  app.mount(root)
  await settle()
}

describe('profile forced 2FA setup', () => {
  it('starts setup automatically and continues to next after enabling', async () => {
    mocks.route.query = { setup2fa: '1', next: '/portal/tickets/7' }
    mocks.portalStore.user.totp_enabled = false
    mocks.setupPortal2FA.mockResolvedValue({
      data: { data: { secret: 'SECRET', uri: 'otpauth://test', qr_code: 'data:image/png;base64,x' } }
    })
    mocks.enablePortal2FA.mockResolvedValue({ data: { data: { recovery_codes: ['one'] } } })
    mocks.portalStore.fetchSession.mockResolvedValue(true)

    await mount()

    expect(mocks.setupPortal2FA).toHaveBeenCalledTimes(1)
    const code = root.querySelector('#totp-enable-code')
    expect(code).not.toBeNull()
    code.value = '123456'
    code.dispatchEvent(new Event('input'))
    await nextTick()

    const enable = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorEnable')
    )
    expect(enable).toBeDefined()
    enable.click()
    await settle()

    expect(mocks.enablePortal2FA).toHaveBeenCalledWith({ code: '123456' })
    expect(mocks.portalStore.clearTwoFactorDeadline).toHaveBeenCalled()
    expect(mocks.push).not.toHaveBeenCalled()
    expect(root.textContent).toContain('one')

    const saved = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorRecoverySaved')
    )
    expect(saved).toBeDefined()
    saved.click()
    await settle()

    expect(mocks.portalStore.fetchSession).toHaveBeenCalledWith(true)
    expect(mocks.push).toHaveBeenCalledWith('/portal/tickets/7')
  })

  it('falls back to the portal home when setup has no next target', async () => {
    mocks.route.query = { setup2fa: '1' }
    mocks.portalStore.user.totp_enabled = false
    mocks.setupPortal2FA.mockResolvedValue({
      data: { data: { secret: 'SECRET', uri: 'otpauth://test', qr_code: 'data:image/png;base64,x' } }
    })
    mocks.enablePortal2FA.mockResolvedValue({ data: { data: { recovery_codes: ['one'] } } })
    mocks.portalStore.fetchSession.mockResolvedValue(true)

    await mount()

    const code = root.querySelector('#totp-enable-code')
    code.value = '123456'
    code.dispatchEvent(new Event('input'))
    await nextTick()
    const enable = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorEnable')
    )
    enable.click()
    await settle()
    const saved = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorRecoverySaved')
    )
    saved.click()
    await settle()

    expect(mocks.push).toHaveBeenCalledWith('/portal')
  })

  it('uses the agent setup API and continues to next for agents', async () => {
    mocks.route.path = '/account/profile'
    mocks.route.query = { setup2fa: '1', next: '/inboxes/all' }
    mocks.portalStore.isContact = false
    mocks.setupAgent2FA.mockResolvedValue({
      data: { data: { secret: 'SECRET', uri: 'otpauth://test', qr_code: 'data:image/png;base64,x' } }
    })
    mocks.enableAgent2FA.mockResolvedValue({ data: { data: { recovery_codes: ['one'] } } })
    mocks.portalStore.fetchSession.mockResolvedValue(true)

    await mount()

    expect(mocks.setupAgent2FA).toHaveBeenCalledTimes(1)
    const code = root.querySelector('#totp-enable-code')
    code.value = '123456'
    code.dispatchEvent(new Event('input'))
    await nextTick()
    const enable = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorEnable')
    )
    enable.click()
    await settle()

    expect(mocks.enableAgent2FA).toHaveBeenCalledWith({ code: '123456' })
    const saved = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorRecoverySaved')
    )
    saved.click()
    await settle()

    expect(mocks.userStore.getCurrentUser).toHaveBeenCalled()
    expect(mocks.portalStore.fetchSession).toHaveBeenCalledWith(true)
    expect(mocks.push).toHaveBeenCalledWith('/inboxes/all')
  })

  it('sends agents without a next target to the assigned inbox', async () => {
    mocks.route.path = '/account/profile'
    mocks.route.query = { setup2fa: '1' }
    mocks.portalStore.isContact = false
    mocks.setupAgent2FA.mockResolvedValue({
      data: { data: { secret: 'SECRET', uri: 'otpauth://test', qr_code: 'data:image/png;base64,x' } }
    })
    mocks.enableAgent2FA.mockResolvedValue({ data: { data: { recovery_codes: ['one'] } } })
    mocks.portalStore.fetchSession.mockResolvedValue(true)

    await mount()

    const code = root.querySelector('#totp-enable-code')
    code.value = '123456'
    code.dispatchEvent(new Event('input'))
    await nextTick()
    const enable = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorEnable')
    )
    enable.click()
    await settle()
    const saved = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorRecoverySaved')
    )
    saved.click()
    await settle()

    expect(mocks.portalStore.fetchSession).toHaveBeenCalledWith(true)
    expect(mocks.push).toHaveBeenCalledWith('/inboxes/assigned')
  })

  it('continues to the assigned inbox when the portal session refresh fails', async () => {
    mocks.route.path = '/account/profile'
    mocks.route.query = { setup2fa: '1' }
    mocks.portalStore.isContact = false
    mocks.setupAgent2FA.mockResolvedValue({
      data: { data: { secret: 'SECRET', uri: 'otpauth://test', qr_code: 'data:image/png;base64,x' } }
    })
    mocks.enableAgent2FA.mockResolvedValue({ data: { data: { recovery_codes: ['one'] } } })
    mocks.portalStore.fetchSession.mockRejectedValue(new Error('404'))

    await mount()

    const code = root.querySelector('#totp-enable-code')
    code.value = '123456'
    code.dispatchEvent(new Event('input'))
    await nextTick()
    const enable = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorEnable')
    )
    enable.click()
    await settle()
    const saved = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('account.twoFactorRecoverySaved')
    )
    saved.click()
    await settle()

    expect(mocks.userStore.getCurrentUser).toHaveBeenCalled()
    expect(mocks.portalStore.fetchSession).toHaveBeenCalledWith(true)
    expect(mocks.push).toHaveBeenCalledWith('/inboxes/assigned')
  })
})
