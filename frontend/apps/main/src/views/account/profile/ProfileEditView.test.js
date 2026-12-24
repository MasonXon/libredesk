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
  mocks.setupPortal2FA.mockReset()
  mocks.setupAgent2FA.mockReset()
})

const mount = async () => {
  root = document.createElement('div')
  document.body.append(root)
  app = createApp(ProfileEditView)
  app.config.globalProperties.$t = (key) => key
  app.mount(root)
  await settle()
}

const setupPayload = (secret, qrCode = `data:image/png;base64,${secret}`) => ({
  data: { data: { secret, uri: `otpauth://totp/${secret}`, qr_code: qrCode } }
})

const findButton = (label) =>
  [...root.querySelectorAll('button')].find((button) => button.textContent.includes(label))

const clickButton = async (label) => {
  const button = findButton(label)
  expect(button).toBeDefined()
  button.click()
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

describe('profile 2FA setup reset', () => {
  it('replaces the portal QR code and clears the entered code', async () => {
    mocks.route.query = { setup2fa: '1' }
    mocks.setupPortal2FA
      .mockResolvedValueOnce(setupPayload('FIRST', 'data:image/png;base64,first'))
      .mockResolvedValueOnce(setupPayload('SECOND', 'data:image/png;base64,second'))

    await mount()

    const code = root.querySelector('#totp-enable-code')
    code.value = '123456'
    code.dispatchEvent(new Event('input'))
    await nextTick()
    expect(root.querySelector('img').getAttribute('src')).toBe('data:image/png;base64,first')
    expect(root.textContent).toContain('FIRST')

    await clickButton('account.twoFactorResetSetup')

    expect(mocks.setupPortal2FA).toHaveBeenLastCalledWith({ reset: true })
    expect(root.querySelector('img').getAttribute('src')).toBe('data:image/png;base64,second')
    expect(root.textContent).toContain('SECOND')
    expect(root.querySelector('#totp-enable-code').value).toBe('')
  })

  it('resets agent setup through the agent API', async () => {
    mocks.route.path = '/account/profile'
    mocks.route.query = { setup2fa: '1' }
    mocks.portalStore.isContact = false
    mocks.setupAgent2FA
      .mockResolvedValueOnce(setupPayload('AGENT1'))
      .mockResolvedValueOnce(setupPayload('AGENT2'))

    await mount()
    expect(mocks.setupAgent2FA).toHaveBeenCalledTimes(1)

    await clickButton('account.twoFactorResetSetup')

    expect(mocks.setupAgent2FA).toHaveBeenLastCalledWith({ reset: true })
    expect(root.textContent).toContain('AGENT2')
    expect(mocks.setupPortal2FA).not.toHaveBeenCalled()
  })

  it('keeps the current QR code and shows an error when reset fails', async () => {
    mocks.route.query = { setup2fa: '1' }
    mocks.setupPortal2FA
      .mockResolvedValueOnce(setupPayload('FIRST', 'data:image/png;base64,first'))
      .mockRejectedValueOnce(new Error('reset failed'))

    await mount()
    await clickButton('account.twoFactorResetSetup')

    expect(root.querySelector('img').getAttribute('src')).toBe('data:image/png;base64,first')
    expect(root.textContent).toContain('FIRST')
    expect(mocks.emit).toHaveBeenCalledWith('show-toast', expect.objectContaining({
      variant: 'destructive',
      description: 'reset failed'
    }))
  })

  it('starts setup on demand outside forced setup and supports reset and cancel', async () => {
    mocks.setupPortal2FA
      .mockResolvedValueOnce(setupPayload('FIRST', 'data:image/png;base64,first'))
      .mockResolvedValueOnce(setupPayload('SECOND', 'data:image/png;base64,second'))

    await mount()

    expect(mocks.setupPortal2FA).not.toHaveBeenCalled()
    expect(findButton('account.twoFactorResetSetup')).toBeUndefined()

    await clickButton('account.twoFactorEnable')
    expect(mocks.setupPortal2FA).toHaveBeenCalledTimes(1)
    expect(root.textContent).toContain('FIRST')
    expect(findButton('account.twoFactorResetSetup')).toBeDefined()
    expect(findButton('globals.messages.cancel')).toBeDefined()

    await clickButton('account.twoFactorResetSetup')
    expect(mocks.setupPortal2FA).toHaveBeenLastCalledWith({ reset: true })
    expect(root.textContent).toContain('SECOND')

    await clickButton('globals.messages.cancel')
    expect(root.querySelector('img')).toBeNull()
    expect(findButton('account.twoFactorResetSetup')).toBeUndefined()
    expect(findButton('account.twoFactorEnable')).toBeDefined()
  })

  it('does not start a second setup request while one is in flight', async () => {
    let resolveFirst
    mocks.setupPortal2FA.mockImplementationOnce(() => new Promise((resolve) => {
      resolveFirst = resolve
    }))

    await mount()
    const enableButton = findButton('account.twoFactorEnable')
    enableButton.click()
    enableButton.click()
    await nextTick()

    expect(mocks.setupPortal2FA).toHaveBeenCalledTimes(1)
    resolveFirst(setupPayload('FIRST'))
    await settle()
    expect(root.textContent).toContain('FIRST')

    let resolveReset
    mocks.setupPortal2FA.mockImplementationOnce(() => new Promise((resolve) => {
      resolveReset = resolve
    }))
    const resetButton = findButton('account.twoFactorResetSetup')
    resetButton.click()
    resetButton.click()
    await nextTick()

    expect(mocks.setupPortal2FA).toHaveBeenCalledTimes(2)
    resolveReset(setupPayload('SECOND'))
    await settle()
    expect(root.textContent).toContain('SECOND')
  })
})
