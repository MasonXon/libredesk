// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const { api, emitter, settings, userStore } = vi.hoisted(() => ({
  api: {
    approveSSOAccessRequestAgent: vi.fn(),
    approveSSOAccessRequestContact: vi.fn()
  },
  emitter: { emit: vi.fn() },
  settings: { public_config: {} },
  userStore: { can: vi.fn() }
}))

vi.mock('@/api', () => ({ default: api }))
vi.mock('@/composables/useEmitter', () => ({ useEmitter: () => emitter }))
vi.mock('@/stores/appSettings', () => ({ useAppSettingsStore: () => settings }))
vi.mock('@/stores/user', () => ({ useUserStore: () => userStore }))
vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error.message })
}))
vi.mock('@shared-ui/components/ui/dialog/index.js', async () => {
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Dialog: {
      props: ['open'],
      setup: (props, { slots }) => () =>
        h('div', { 'data-open': String(props.open) }, slots.default?.())
    },
    DialogContent: container(),
    DialogDescription: container('p'),
    DialogFooter: container(),
    DialogHeader: container(),
    DialogTitle: container('h2')
  }
})
vi.mock('@shared-ui/components/ui/radio-group/index.js', async () => {
  const { h, inject, provide } = await import('vue')
  return {
    RadioGroup: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { emit, slots, attrs }) => {
        provide('sso-access-role', (value) => emit('update:modelValue', value))
        return () => h('div', attrs, slots.default?.())
      }
    },
    RadioGroupItem: {
      props: ['id', 'value', 'disabled'],
      setup: (props, { attrs }) => {
        const choose = inject('sso-access-role')
        return () =>
          h(
            'button',
            {
              ...attrs,
              id: props.id,
              type: 'button',
              disabled: props.disabled,
              'data-value': props.value,
              onClick: () => {
                if (!props.disabled) choose(props.value)
              }
            },
            props.value
          )
      }
    }
  }
})
vi.mock('@shared-ui/components/ui/input/index.js', async () => {
  const { h } = await import('vue')
  return {
    Input: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { emit, attrs }) => () =>
        h('input', {
          ...attrs,
          value: props.modelValue,
          onInput: (event) => emit('update:modelValue', event.target.value)
        })
    }
  }
})
vi.mock('@shared-ui/components/ui/label/index.js', async () => {
  const { h } = await import('vue')
  return {
    Label: {
      setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/button/index.js', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      props: ['variant', 'size', 'isLoading', 'disabled'],
      setup: (props, { slots, attrs }) => () =>
        h(
          'button',
          {
            ...attrs,
            type: 'button',
            disabled: props.disabled || props.isLoading
          },
          slots.default?.()
        )
    }
  }
})

import ReviewDialog from './ReviewDialog.vue'

const translations = {
  'globals.messages.cancel': 'Cancel',
  'ssoAccess.approveTitle': 'Approve access request',
  'ssoAccess.approve': 'Approve',
  'ssoAccess.approved': 'Access request approved.',
  'ssoAccess.role': 'Account type',
  'ssoAccess.roleAgent': 'Agent',
  'ssoAccess.roleAgentDescription': 'Creates an agent account with the fixed Agent role.',
  'ssoAccess.roleContact': 'Customer',
  'ssoAccess.roleContactDescription': 'Creates a customer portal contact.',
  'ssoAccess.roleContactDisabledPortal': 'The customer portal is turned off.',
  'ssoAccess.roleContactDisabledPermission': "You don't have permission to create customer contacts.",
  'ssoAccess.firstName': 'First name',
  'ssoAccess.lastName': 'Last name',
  'ssoAccess.source': 'Sign-in source',
  'ssoAccess.sourceAgent': 'Agent sign-in',
  'ssoAccess.sourcePortal': 'Customer portal',
  'ssoAccess.emailVerified': 'Email verified',
  'ssoAccess.emailUnverified': 'Email not verified',
  'globals.terms.email': 'Email'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

const request = {
  id: 7,
  email: 'new@example.com',
  first_name: 'Mei',
  last_name: 'Zhang',
  source: 'agent',
  email_verified: true
}

let app
let container

const settle = async () => {
  for (let i = 0; i < 8; i++) await nextTick()
}

const mountDialog = async ({
  requestOverrides = {},
  onUpdateOpen = vi.fn(),
  onReviewed = vi.fn()
} = {}) => {
  container = document.createElement('div')
  document.body.append(container)
  app = createApp({
    render: () =>
      h(ReviewDialog, {
        open: true,
        request: { ...request, ...requestOverrides },
        'onUpdate:open': onUpdateOpen,
        onReviewed
      })
  })
  app.use(i18n)
  app.mount(container)
  await settle()
  return { onUpdateOpen, onReviewed }
}

const buttonByText = (text) =>
  [...container.querySelectorAll('button')].find((button) => button.textContent.trim() === text)

const setInput = async (selector, value) => {
  const input = container.querySelector(selector)
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}

beforeEach(() => {
  vi.clearAllMocks()
  settings.public_config = { 'app.customer_portal_enabled': true }
  userStore.can.mockReturnValue(true)
  api.approveSSOAccessRequestAgent.mockResolvedValue({})
  api.approveSSOAccessRequestContact.mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  container?.remove()
  app = undefined
  container = undefined
})

describe('SSO access review dialog', () => {
  it('defaults to an agent account for agent sign-in and approves it', async () => {
    const { onUpdateOpen, onReviewed } = await mountDialog()

    expect(container.querySelector('#sso-access-first-name').value).toBe(request.first_name)
    expect(container.querySelector('#sso-access-last-name').value).toBe(request.last_name)
    expect(container.textContent).toContain('Agent sign-in')
    expect(container.textContent).toContain('Email verified')

    await setInput('#sso-access-first-name', 'Mei-Lin')
    buttonByText('Approve').click()
    await settle()

    expect(api.approveSSOAccessRequestAgent).toHaveBeenCalledWith(7, {
      first_name: 'Mei-Lin',
      last_name: request.last_name
    })
    expect(api.approveSSOAccessRequestContact).not.toHaveBeenCalled()
    expect(onUpdateOpen).toHaveBeenCalledWith(false)
    expect(onReviewed).toHaveBeenCalled()
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Access request approved.'
    })
  })

  it('defaults to a customer contact for portal requests', async () => {
    await mountDialog({ requestOverrides: { source: 'portal' } })

    expect(container.textContent).toContain('Customer portal')
    buttonByText('Approve').click()
    await settle()

    expect(api.approveSSOAccessRequestContact).toHaveBeenCalledWith(7, {
      first_name: request.first_name,
      last_name: request.last_name
    })
    expect(api.approveSSOAccessRequestAgent).not.toHaveBeenCalled()
  })

  it('falls back to an agent for portal requests when customer accounts are unavailable', async () => {
    settings.public_config = { 'app.customer_portal_enabled': false }
    await mountDialog({ requestOverrides: { source: 'portal', email_verified: false } })

    expect(container.querySelector('#sso-access-role-contact').disabled).toBe(true)
    expect(container.textContent).toContain('Email not verified')
    buttonByText('Approve').click()
    await settle()

    expect(api.approveSSOAccessRequestAgent).toHaveBeenCalledWith(7, {
      first_name: request.first_name,
      last_name: request.last_name
    })
    expect(api.approveSSOAccessRequestContact).not.toHaveBeenCalled()
  })

  it('creates a customer contact when the customer role is selected', async () => {
    const { onUpdateOpen } = await mountDialog()

    container.querySelector('#sso-access-role-contact').click()
    await nextTick()
    await setInput('#sso-access-last-name', 'Li')
    buttonByText('Approve').click()
    await settle()

    expect(api.approveSSOAccessRequestContact).toHaveBeenCalledWith(7, {
      first_name: 'Mei',
      last_name: 'Li'
    })
    expect(api.approveSSOAccessRequestAgent).not.toHaveBeenCalled()
    expect(onUpdateOpen).toHaveBeenCalledWith(false)
  })

  it('disables the customer role while the portal is off', async () => {
    settings.public_config = { 'app.customer_portal_enabled': false }
    await mountDialog()

    expect(container.querySelector('#sso-access-role-contact').disabled).toBe(true)
    expect(container.textContent).toContain('The customer portal is turned off.')
  })

  it('disables the customer role without contact permissions', async () => {
    userStore.can.mockReturnValue(false)
    await mountDialog()

    expect(container.querySelector('#sso-access-role-contact').disabled).toBe(true)
    expect(userStore.can).toHaveBeenCalledWith('contacts:write')
    expect(container.textContent).toContain(
      "You don't have permission to create customer contacts."
    )
  })

  it('keeps the dialog open and shows an error when approval fails', async () => {
    api.approveSSOAccessRequestAgent.mockRejectedValue(new Error('approval failed'))
    const { onUpdateOpen, onReviewed } = await mountDialog()

    buttonByText('Approve').click()
    await settle()

    expect(onUpdateOpen).not.toHaveBeenCalled()
    expect(onReviewed).not.toHaveBeenCalled()
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'approval failed'
    })
  })
})
