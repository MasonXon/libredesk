// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'

const {
  getPreferences,
  savePreferences,
  getFeishuBinding,
  getFeishuAuthorizeURL,
  unbindFeishu,
  refresh,
  enable,
  disable,
  emit,
  routeState,
  replace
} = vi.hoisted(() => ({
  getPreferences: vi.fn(),
  savePreferences: vi.fn().mockResolvedValue({}),
  getFeishuBinding: vi.fn(),
  getFeishuAuthorizeURL: vi.fn(),
  unbindFeishu: vi.fn().mockResolvedValue({}),
  refresh: vi.fn(),
  enable: vi.fn().mockResolvedValue(true),
  disable: vi.fn().mockResolvedValue(),
  emit: vi.fn(),
  routeState: { path: '/account/notifications', query: {} },
  replace: vi.fn().mockResolvedValue()
}))

vi.mock('@/api', () => ({
  default: {
    getNotificationPreferences: getPreferences,
    updateNotificationPreferences: savePreferences,
    getFeishuBinding,
    getFeishuAuthorizeURL,
    unbindFeishu
  }
}))
vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({ replace })
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: translate }) }))
vi.mock('@/composables/useEmitter', () => ({ useEmitter: () => ({ emit }) }))
vi.mock('@shared-ui/utils/http.js', () => ({ handleHTTPError: (error) => error }))
vi.mock('@/composables/usePushNotifications', () => ({
  usePushNotifications: () => ({
    supported: ref(true),
    enabled: ref(false),
    permission: ref('granted'),
    refresh,
    enable,
    disable
  })
}))
vi.mock('@shared-ui/components/ui/switch', () => ({
  Switch: {
    props: ['checked', 'disabled'],
    emits: ['update:checked'],
    setup:
      (props, { emit, attrs }) =>
      () =>
        h('button', {
          type: 'button',
          disabled: props.disabled,
          'aria-label': attrs['aria-label'],
          onClick: () => emit('update:checked', !props.checked)
        })
  }
}))
vi.mock('@shared-ui/components/ui/alert-dialog', async () => {
  const { h } = await import('vue')
  const slotComponent = (tag, extra = {}) => ({
    setup: (_, { slots, attrs }) => () => h(tag, { ...extra, ...attrs }, slots.default?.())
  })
  return {
    AlertDialog: {
      props: ['open'],
      setup: (props, { slots }) => () =>
        props.open ? h('div', { 'data-alert-dialog': '' }, slots.default?.()) : null
    },
    AlertDialogContent: slotComponent('div'),
    AlertDialogHeader: slotComponent('div'),
    AlertDialogTitle: slotComponent('p'),
    AlertDialogDescription: slotComponent('p'),
    AlertDialogFooter: slotComponent('div'),
    AlertDialogCancel: slotComponent('button', { type: 'button' }),
    AlertDialogAction: slotComponent('button', { type: 'button', 'data-alert-dialog-action': '' })
  }
})

function translate(key, params) {
  if (key === 'account.feishu.boundTo') return `Bound account: ${params.name}`
  if (key === 'notification.channelToggleLabel') return `${params.channel}:${params.type}`
  return key
}

import NotificationPreferences from './NotificationPreferences.vue'

let app
let root
const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const defaultFeishuBinding = {
  configured: true,
  bound: false,
  feishu_enabled: false,
  binding: null
}

const mount = async (vapidPublicKey = 'test-key') => {
  getPreferences.mockResolvedValue({
    data: {
      data: {
        email_enabled: true,
        vapid_public_key: vapidPublicKey,
        push_endpoints: ['https://push.example/subscription'],
        preferences: [
          { notification_type: 'new_reply', channel: 'email', enabled: true },
          { notification_type: 'new_reply', channel: 'in_app', enabled: false }
        ]
      }
    }
  })
  root = document.createElement('div')
  document.body.append(root)
  app = createApp(NotificationPreferences)
  app.config.globalProperties.$t = translate
  app.mount(root)
  await settle()
}

const channelLabelKeys = {
  in_app: 'globals.terms.inApp',
  email: 'globals.terms.email',
  push: 'globals.terms.browser',
  feishu: 'globals.terms.feishu'
}

const channelSwitch = (channelKey) =>
  root.querySelector(
    `button[aria-label="${channelLabelKeys[channelKey]}:notification.type.newReply"]`
  )

afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.unstubAllGlobals()
  vi.clearAllMocks()
  routeState.query = {}
})

beforeEach(() => {
  getFeishuBinding.mockResolvedValue({
    data: { data: { ...defaultFeishuBinding } }
  })
  getFeishuAuthorizeURL.mockResolvedValue({
    data: { data: { url: 'https://open.feishu.cn/open-apis/authen/v1/authorize?state=abc' } }
  })
})

describe('notification preferences', () => {
  it('shows a loader until preferences are loaded', async () => {
    let finishLoad
    getPreferences.mockReturnValueOnce(
      new Promise((resolve) => {
        finishLoad = resolve
      })
    )
    root = document.createElement('div')
    document.body.append(root)
    app = createApp(NotificationPreferences)
    app.config.globalProperties.$t = translate
    app.mount(root)
    await nextTick()

    expect(root.querySelector('[role="status"]')).not.toBeNull()
    expect(root.querySelectorAll('button')).toHaveLength(0)

    finishLoad({
      data: {
        data: {
          email_enabled: true,
          vapid_public_key: 'test-key',
          push_endpoints: [],
          preferences: []
        }
      }
    })
    await settle()

    expect(root.querySelector('[role="status"]')).toBeNull()
    expect(root.querySelectorAll('button')).toHaveLength(1)
  })

  it('saves a channel toggle', async () => {
    await mount()
    const email = channelSwitch('email')
    expect(email).not.toBeNull()
    email.click()
    await settle()
    expect(savePreferences).toHaveBeenCalledWith([
      { notification_type: 'new_reply', channel: 'email', enabled: false }
    ])
  })

  it('prevents overlapping saves for the same preference', async () => {
    let finishSave
    savePreferences.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishSave = resolve
        })
    )
    await mount()
    const inApp = channelSwitch('in_app')
    const email = channelSwitch('email')

    email.click()
    email.click()
    await nextTick()

    expect(savePreferences).toHaveBeenCalledTimes(1)
    expect(email.disabled).toBe(true)
    expect(inApp.disabled).toBe(false)

    inApp.click()
    await settle()
    expect(savePreferences).toHaveBeenCalledTimes(2)

    finishSave({})
    await settle()
    expect(email.disabled).toBe(false)
  })

  it('restores this browser push state from the saved endpoints', async () => {
    await mount()
    expect(refresh).toHaveBeenCalledWith('test-key', ['https://push.example/subscription'])
  })

  it('disables browser notifications when push is unavailable', async () => {
    await mount('')
    const browserPush = root.querySelector('button')
    expect(browserPush.disabled).toBe(true)
    expect(root.textContent).toContain('notification.browserPush.unavailable')
  })

  it('shows a loader while browser notifications are being enabled', async () => {
    let finishEnable
    enable.mockReturnValueOnce(
      new Promise((resolve) => {
        finishEnable = resolve
      })
    )
    await mount()

    root.querySelector('button').click()
    await nextTick()

    expect(root.querySelector('.animate-dot-flashing')).not.toBeNull()
    finishEnable(true)
    await settle()
    expect(root.querySelector('.animate-dot-flashing')).toBeNull()
  })

  it('disables Feishu switches until the agent binds an account', async () => {
    getFeishuBinding.mockResolvedValueOnce({
      data: {
        data: {
          configured: true,
          bound: false,
          feishu_enabled: true,
          binding: null
        }
      }
    })
    await mount()

    expect(root.textContent).toContain('account.feishu.title')
    expect(root.textContent).toContain('account.feishu.bindFirst')
    expect(channelSwitch('feishu').disabled).toBe(true)

    const bindButton = [...root.querySelectorAll('button')].find(
      (button) => button.textContent.trim() === 'account.feishu.bind'
    )
    expect(bindButton).toBeDefined()
    vi.stubGlobal('location', { href: '' })
    bindButton.click()
    await settle()

    expect(getFeishuAuthorizeURL).toHaveBeenCalled()
    expect(window.location.href).toBe(
      'https://open.feishu.cn/open-apis/authen/v1/authorize?state=abc'
    )
  })

  it('enables Feishu switches and unbinds a bound account', async () => {
    getFeishuBinding.mockResolvedValue({
      data: {
        data: {
          configured: true,
          bound: true,
          feishu_enabled: true,
          binding: { display_name: 'Alice', bound_at: '2026-01-01T00:00:00Z' }
        }
      }
    })
    await mount()

    expect(root.textContent).toContain('Bound account: Alice')
    expect(channelSwitch('feishu').disabled).toBe(false)

    const unbindButton = [...root.querySelectorAll('button')].find(
      (button) => button.textContent.trim() === 'account.feishu.unbind'
    )
    expect(unbindButton).toBeDefined()
    unbindButton.click()
    await settle()

    const action = root.querySelector('[data-alert-dialog-action]')
    expect(action).not.toBeNull()
    action.click()
    await settle()

    expect(unbindFeishu).toHaveBeenCalled()
    expect(getFeishuBinding).toHaveBeenCalledTimes(2)
  })

  it('shows a success toast for the OAuth callback and clears the query', async () => {
    routeState.query = { feishu: 'bound' }
    await mount()

    expect(emit).toHaveBeenCalledWith('show-toast', {
      description: 'account.feishu.bindSuccess'
    })
    expect(replace).toHaveBeenCalledWith({ path: '/account/notifications', query: {} })
  })

  it('shows an already-bound toast for a binding conflict', async () => {
    routeState.query = { feishu: 'error', reason: 'already_bound' }
    await mount()

    expect(emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'account.feishu.alreadyBound'
    })
    expect(replace).toHaveBeenCalledWith({ path: '/account/notifications', query: {} })
  })
})
