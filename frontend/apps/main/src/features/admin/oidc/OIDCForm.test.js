// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

vi.mock('@shared-ui/components/ui/form/index.js', async () => {
  const { useField } = await import('vee-validate')
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    FormField: {
      props: ['name'],
      setup: (props, { slots }) => {
        const { value, handleChange, meta } = useField(props.name)
        return () =>
          slots.default?.({
            componentField: {
              modelValue: value.value,
              'onUpdate:modelValue': handleChange,
              onInput: handleChange,
              onChange: handleChange
            },
            value: value.value,
            handleChange,
            meta
          })
      }
    },
    FormControl: container(),
    FormItem: container(),
    FormLabel: container('label'),
    FormDescription: container('p'),
    FormMessage: container('p')
  }
})

vi.mock('@shared-ui/components/ui/checkbox/index.js', async () => {
  const { h } = await import('vue')
  return {
    Checkbox: {
      props: ['checked', 'id'],
      emits: ['update:checked'],
      setup: (props, { emit }) => () =>
        h('input', {
          type: 'checkbox',
          id: props.id,
          checked: !!props.checked,
          onChange: (event) => emit('update:checked', event.target.checked)
        })
    }
  }
})

vi.mock('@shared-ui/components/ui/button/index.js', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      setup: (_, { slots, attrs }) => () => h('button', attrs, slots.default?.())
    }
  }
})

vi.mock('@shared-ui/utils/clipboard.js', () => ({
  copyToClipboard: vi.fn(async () => true)
}))

vi.mock('@shared-ui/components/ui/label/index.js', async () => {
  const { h } = await import('vue')
  return {
    Label: {
      setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
    }
  }
})

vi.mock('@shared-ui/components/ui/input/index.js', async () => {
  const { h } = await import('vue')
  return {
    Input: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { attrs }) => () => h('input', { ...attrs, value: props.modelValue })
    }
  }
})

vi.mock('@shared-ui/components/ui/select/index.js', async () => {
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: container(),
    SelectTrigger: container(),
    SelectValue: container(),
    SelectContent: container(),
    SelectGroup: container(),
    SelectItem: container()
  }
})

import OIDCForm from './OIDCForm.vue'
import { copyToClipboard } from '@shared-ui/utils/clipboard.js'

const translations = {
  'globals.messages.required': 'Required',
  'globals.messages.create': 'Create',
  'globals.messages.save': 'Save',
  'globals.messages.copied': 'Copied to clipboard',
  'globals.messages.copyFailed': 'Could not copy to clipboard',
  'globals.terms.enabled': 'Enabled',
  'globals.terms.provider': 'Provider',
  'globals.terms.name': 'Name',
  'globals.terms.providerURL': 'Provider URL',
  'globals.terms.logoUrl': 'Logo URL',
  'globals.terms.clientID': 'Client ID',
  'globals.terms.clientSecret': 'Client secret',
  'globals.terms.callbackURL': 'Callback URL',
  'globals.terms.copy': 'Copy',
  'admin.sso.enabledForPortal': 'Enable on the customer portal',
  'admin.sso.logoURLDescription': 'Logo URL to display on the login page.',
  'admin.sso.setThisUrlForCallback':
    "This callback URL is generated from the app root URL and cannot be edited. Copy it into your identity provider's settings.",
  'admin.sso.requireApproval': 'Require login approval',
  'admin.sso.requireApprovalDescription':
    'When disabled, SSO sign-in creates accounts automatically.',
  'admin.sso.verifyEmailDescription': 'Disabling this allows sign in without confirming email ownership.'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

const validValues = {
  name: 'Provider',
  provider_url: 'https://id.example.com',
  client_id: 'client-id',
  client_secret: 'client-secret'
}

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountForm = async (initialValues, submitForm = vi.fn(), isNewForm = true) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(OIDCForm, {
    initialValues,
    submitForm,
    isNewForm
  })
  app.use(i18n)
  app.mount(host)
  await settle()
  return submitForm
}

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('OIDCForm login approval', () => {
  it('leaves require_approval unchecked by default and submits false', async () => {
    const submitForm = await mountForm({ ...validValues, provider: 'Google' })
    const checkbox = host.querySelector('#require-approval')

    expect(checkbox.checked).toBe(false)
    expect(host.textContent).toContain('Require login approval')
    expect(host.textContent).toContain(
      'When disabled, SSO sign-in creates accounts automatically.'
    )

    host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(submitForm).toHaveBeenCalled())
    expect(submitForm.mock.calls[0][0].require_approval).toBe(false)
  })

  it('checks require_approval when the saved provider enables it', async () => {
    await mountForm({ ...validValues, require_approval: true })
    expect(host.querySelector('#require-approval').checked).toBe(true)
  })
})

describe('OIDCForm callback URL', () => {
  it('shows the generated callback URL as read-only with a copy action', async () => {
    const redirectURI = 'https://desk.example.com/api/v1/oidc/1/finish'
    await mountForm({ ...validValues, redirect_uri: redirectURI }, vi.fn(), false)

    const input = host.querySelector('input[readonly]')
    expect(input).not.toBeNull()
    expect(input.value).toBe(redirectURI)
    expect(input.classList.contains('bg-muted')).toBe(true)
    expect(input.classList.contains('text-muted-foreground')).toBe(true)
    expect(input.classList.contains('cursor-default')).toBe(true)
    expect(input.classList.contains('font-mono')).toBe(true)
    expect(input.classList.contains('text-xs')).toBe(true)

    const copyButton = host.querySelector('button[aria-label="Copy"]')
    expect(copyButton).not.toBeNull()
    expect(copyButton.getAttribute('type')).toBe('button')

    copyButton.click()
    await vi.waitFor(() => expect(copyToClipboard).toHaveBeenCalledWith(redirectURI))
  })

  it('hides the callback URL when creating a provider', async () => {
    await mountForm({ ...validValues })

    expect(host.textContent).not.toContain('Callback URL')
    expect(host.querySelector('input[readonly]')).toBeNull()
  })
})
