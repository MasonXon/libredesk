// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'

const { getFeishuApp, saveFeishuApp, testFeishuApp, emit } = vi.hoisted(() => ({
  getFeishuApp: vi.fn(),
  saveFeishuApp: vi.fn(),
  testFeishuApp: vi.fn(),
  emit: vi.fn()
}))

vi.mock('@main/api', () => ({
  default: {
    getFeishuApp,
    saveFeishuApp,
    testFeishuApp
  }
}))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key) => key })
}))
vi.mock('@main/composables/useEmitter', () => ({ useEmitter: () => ({ emit }) }))
vi.mock('@shared-ui/utils/http.js', () => ({ handleHTTPError: (error) => error }))
vi.mock('@main/layouts/admin/AdminSplitLayout.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots }) => () =>
        h('div', [slots.content?.(), h('aside', slots.help?.())])
    }
  }
})
vi.mock('@main/components/layout/LoadingOverlay.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['loading'],
      setup: (props, { slots }) => () =>
        h('div', { 'data-loading': String(props.loading) }, slots.default?.())
    }
  }
})
vi.mock('@/components/button/CopyButton.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['text'],
      setup: (props, { attrs }) => () =>
        h('button', { type: 'button', ...attrs, 'data-copy-text': props.text }, 'copy')
    }
  }
})
vi.mock('@shared-ui/components/ui/button', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      props: ['isLoading', 'disabled'],
      setup: (props, { slots, attrs }) => () =>
        h('button', { ...attrs, disabled: props.isLoading || props.disabled }, slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/input', async () => {
  const { h } = await import('vue')
  return {
    Input: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup:
        (props, { emit, attrs }) =>
        () =>
          h('input', {
            ...attrs,
            value: props.modelValue,
            onInput: (event) => emit('update:modelValue', event.target.value)
          })
    }
  }
})
vi.mock('@shared-ui/components/ui/label', async () => {
  const { h } = await import('vue')
  return {
    Label: {
      setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/switch', async () => {
  const { h } = await import('vue')
  return {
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
            'aria-checked': String(!!props.checked),
            onClick: () => emit('update:checked', !props.checked)
          })
    }
  }
})
vi.mock('@shared-ui/components/ui/select', async () => {
  const { h } = await import('vue')
  const slotComponent = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup:
        (props, { slots, attrs }) =>
        () =>
          h('div', { ...attrs, 'data-select-value': props.modelValue }, slots.default?.())
    },
    SelectTrigger: slotComponent('div'),
    SelectValue: slotComponent('span'),
    SelectContent: slotComponent('div'),
    SelectGroup: slotComponent('div'),
    SelectItem: slotComponent('div')
  }
})

import FeishuSettings from './FeishuSettings.vue'

let app
let root
const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mount = async () => {
  root = document.createElement('div')
  document.body.append(root)
  app = createApp(FeishuSettings)
  app.config.globalProperties.$t = (key) => key
  app.mount(root)
  await settle()
}

const setInput = async (selector, value) => {
  const input = root.querySelector(selector)
  expect(input).not.toBeNull()
  input.value = value
  input.dispatchEvent(new Event('input'))
  await nextTick()
}

const buttonByText = (text) =>
  [...root.querySelectorAll('button')].find((button) => button.textContent.trim() === text)

afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.clearAllMocks()
})

beforeEach(() => {
  saveFeishuApp.mockImplementation(async (payload) => ({
    data: { data: { ...payload, app_secret: '••••••••••', has_secret: true } }
  }))
  testFeishuApp.mockResolvedValue({ data: { data: true } })
})

describe('Feishu admin settings', () => {
  it('shows the masked secret and saves it back unchanged', async () => {
    const redirectURI = 'https://desk.example.com/api/v1/feishu/oauth/callback'
    getFeishuApp.mockResolvedValue({
      data: {
        data: {
          id: 1,
          name: 'Feishu',
          app_id: 'cli_123',
          app_secret: '••••••••••',
          has_secret: true,
          base_url: 'https://open.feishu.cn',
          enabled: true,
          redirect_uri: redirectURI
        }
      }
    })
    await mount()

    expect(root.querySelector('#feishu-app-id').value).toBe('cli_123')
    expect(root.querySelector('#feishu-app-secret').value).toBe('••••••••••')
    expect(root.querySelector('#feishu-callback-url').value).toBe(redirectURI)
    expect(root.querySelector('#feishu-callback-url').readOnly).toBe(true)
    expect(root.querySelector('[data-copy-text]').getAttribute('data-copy-text')).toBe(redirectURI)

    root.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(saveFeishuApp).toHaveBeenCalledWith(
      expect.objectContaining({
        app_id: 'cli_123',
        app_secret: '••••••••••',
        base_url: 'https://open.feishu.cn',
        enabled: true,
        has_secret: true
      })
    )
    expect(emit).toHaveBeenCalledWith('show-toast', { description: 'admin.feishu.saved' })
  })

  it('validates required credentials before saving', async () => {
    getFeishuApp.mockResolvedValue({
      data: {
        data: {
          id: 0,
          name: 'Feishu',
          app_id: '',
          app_secret: '',
          has_secret: false,
          base_url: 'https://open.feishu.cn',
          enabled: false,
          redirect_uri: 'https://desk.example.com/api/v1/feishu/oauth/callback'
        }
      }
    })
    await mount()

    root.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(saveFeishuApp).not.toHaveBeenCalled()
    expect(emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'admin.feishu.required'
    })
  })

  it('saves new credentials, toggles enabled, and tests the connection', async () => {
    getFeishuApp.mockResolvedValue({
      data: {
        data: {
          id: 0,
          name: 'Feishu',
          app_id: '',
          app_secret: '',
          has_secret: false,
          base_url: 'https://open.feishu.cn',
          enabled: false,
          redirect_uri: 'https://desk.example.com/api/v1/feishu/oauth/callback'
        }
      }
    })
    await mount()

    await setInput('#feishu-name', 'Lark App')
    await setInput('#feishu-app-id', 'cli_new')
    await setInput('#feishu-app-secret', 'new-secret')
    root.querySelector('button[aria-label="admin.feishu.enabled"]').click()
    await nextTick()

    root.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(saveFeishuApp).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Lark App',
        app_id: 'cli_new',
        app_secret: 'new-secret',
        enabled: true
      })
    )
    expect(root.querySelector('#feishu-app-secret').value).toBe('••••••••••')

    buttonByText('admin.feishu.testConnection').click()
    await settle()
    expect(testFeishuApp).toHaveBeenCalledWith(
      expect.objectContaining({
        app_id: 'cli_new',
        app_secret: '••••••••••',
        enabled: true
      })
    )
    expect(emit).toHaveBeenCalledWith('show-toast', { description: 'admin.feishu.testSuccess' })

    testFeishuApp.mockRejectedValueOnce({ message: 'invalid credentials' })
    buttonByText('admin.feishu.testConnection').click()
    await settle()
    expect(emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'invalid credentials'
    })
  })
})
