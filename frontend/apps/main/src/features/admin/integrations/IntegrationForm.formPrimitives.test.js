// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { useForm } from 'vee-validate'

vi.mock('@shared-ui/components/FormGrid.vue', () => ({
  default: {
    setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/SwitchField.vue', () => ({
  default: {
    props: ['title', 'description', 'checked'],
    emits: ['update:checked'],
    setup: (props, { attrs, emit }) => () =>
      h('div', attrs, [
        props.title,
        props.description,
        h(
          'button',
          {
            type: 'button',
            'data-testid': 'switch-field',
            'data-title': props.title,
            'data-checked': String(Boolean(props.checked)),
            onClick: () => emit('update:checked', !props.checked)
          },
          'toggle'
        )
      ])
  }
}))
vi.mock('@shared-ui/components/ui/tooltip', () => {
  const wrapper = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Tooltip: wrapper(),
    TooltipTrigger: wrapper('span'),
    TooltipContent: wrapper('span')
  }
})
vi.mock('@shared-ui/components/ui/alert-dialog', () => {
  const wrapper = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    AlertDialog: wrapper(),
    AlertDialogContent: wrapper(),
    AlertDialogHeader: wrapper(),
    AlertDialogFooter: wrapper(),
    AlertDialogTitle: wrapper('h2'),
    AlertDialogDescription: wrapper('p'),
    AlertDialogAction: wrapper('button'),
    AlertDialogCancel: wrapper('button')
  }
})
vi.mock('@shared-ui/components/ui/badge', () => ({
  Badge: {
    setup: (_, { slots, attrs }) => () => h('span', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: {
    setup: (_, { slots, attrs }) => () => h('button', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/checkbox', () => ({
  Checkbox: {
    setup: (_, { attrs }) => () => h('input', { ...attrs, type: 'checkbox' })
  }
}))
vi.mock('@shared-ui/components/ui/textarea', () => ({
  Textarea: {
    props: ['modelValue'],
    setup: (props, { attrs }) => () =>
      h('textarea', { ...attrs, value: props.modelValue ?? '' })
  }
}))
vi.mock('@shared-ui/components/ui/select', () => {
  const wrapper = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: wrapper(),
    SelectContent: wrapper(),
    SelectGroup: wrapper(),
    SelectItem: wrapper(),
    SelectTrigger: wrapper('button'),
    SelectValue: wrapper('span')
  }
})
vi.mock('@shared-ui/components/ui/tags-input', () => {
  const wrapper = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    TagsInput: wrapper(),
    TagsInputInput: wrapper('input'),
    TagsInputItem: wrapper(),
    TagsInputItemDelete: wrapper('button'),
    TagsInputItemText: wrapper('span')
  }
})
vi.mock('@/components/button/CopyButton.vue', () => ({
  default: {
    props: ['text', 'variant', 'size', 'showText', 'disabled'],
    setup: (props, { attrs }) => () =>
      h('button', { ...attrs, type: 'button', disabled: props.disabled })
  }
}))
vi.mock('@/components/combobox/SelectTagCombobox.vue', () => ({
  default: { setup: () => () => h('div') }
}))

import IntegrationForm from './IntegrationForm.vue'

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  missingWarn: false,
  fallbackWarn: false,
  messages: { 'en-US': {} }
})

let app
let root

afterEach(() => {
  app?.unmount()
  app = undefined
  root = undefined
})

const initialValues = {
  name: 'Scion',
  enabled: true,
  base_url: 'https://scion.example.com',
  api_token: '',
  sync_direction: 'inbound',
  redaction_enabled: false,
  redaction_mode: 'terms',
  close_on_close: false,
  closed_status: 'Closed',
  tls_insecure: false,
  ca_cert: '-----BEGIN CERTIFICATE-----',
  webhook_secret: ''
}

const mountForm = (props = {}, formValues = {}) => {
  const state = {}
  const Wrapper = {
    setup() {
      const form = useForm({
        initialValues: { ...initialValues, ...formValues },
        keepValuesOnUnmount: true
      })
      state.form = form
      return () => h(IntegrationForm, { form, provider: 'scion', ...props })
    }
  }

  app = createApp(Wrapper)
  app.use(i18n)
  root = document.createElement('div')
  app.mount(root)
  return state.form
}

const switchField = (title) =>
  root.querySelector(`[data-testid="switch-field"][data-title="${title}"]`)

const settle = async () => {
  for (let i = 0; i < 4; i++) await nextTick()
}

describe('IntegrationForm with real shared-ui form primitives', () => {
  it('renders the read-only webhook URL and secret without a FormField', () => {
    mountForm({
      isNewForm: false,
      hasToken: true,
      webhookUrl: 'https://desk.example.com/webhooks/integrations/scion/7',
      webhookSecret: '0123456789abcdef0123456789abcdef'
    })

    const readonlyInputs = [...root.querySelectorAll('input[readonly]')]
    expect(readonlyInputs).toHaveLength(2)
    expect(readonlyInputs.every((input) => input.readOnly)).toBe(true)
    expect(readonlyInputs[0].value).toBe(
      'https://desk.example.com/webhooks/integrations/scion/7'
    )
    expect(readonlyInputs[1].value).toBe('\u2022'.repeat(16))
    expect(readonlyInputs[1].value).not.toBe('0123456789abcdef0123456789abcdef')
    expect(readonlyInputs[1].type).toBe('password')
    expect(readonlyInputs.every((input) => input.classList.contains('bg-muted'))).toBe(true)
    expect(
      readonlyInputs.every((input) => input.classList.contains('text-muted-foreground'))
    ).toBe(true)
    const urlLabel = root.querySelector(`label[for="${readonlyInputs[0].id}"]`)
    const secretLabel = root.querySelector(`label[for="${readonlyInputs[1].id}"]`)
    expect(urlLabel.textContent).toContain('admin.integrations.webhookUrl')
    expect(secretLabel.textContent).toContain('admin.integrations.webhookSecret')
    expect(root.textContent).toContain('admin.integrations.webhookUrl')
    expect(root.textContent).toContain('admin.integrations.webhookSecret')
    expect(root.textContent).toContain('admin.integrations.webhookSecret.description')
  })

  it('keeps outbound rule values after collapsing the card', async () => {
    const form = mountForm(
      { isNewForm: false },
      {
        sync_direction: 'outbound',
        outbound_rules: [
          {
            trigger: { tags: ['vip'], statuses: [], priorities: [] },
            target: 'group/a',
            labels: ['bug'],
            sla_warn_mode: 'fixed',
            sla_warn_before: '30m'
          }
        ]
      }
    )

    const toggle = root.querySelector('[data-testid="toggle-outbound-rule"]')
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    toggle.click()
    await settle()
    expect(toggle.getAttribute('aria-expanded')).toBe('true')

    const targetInput = root.querySelector('input[placeholder="namespace/repo or orgs/org"]')
    expect(targetInput.value).toBe('group/a')
    form.setFieldValue('outbound_rules[0].target', 'group/edited')
    await settle()

    toggle.click()
    await settle()

    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    expect(root.querySelector('input[placeholder="namespace/repo or orgs/org"]')).toBeNull()
    const submitted = await new Promise((resolve) => {
      const submit = form.handleSubmit((values) => resolve({ ...values }))
      submit()
    })
    expect(submitted.outbound_rules[0].target).toBe('group/edited')
    expect(submitted.outbound_rules[0].trigger.tags).toEqual(['vip'])
  })

  it('expands an outbound rule when vee-validate reports its validation error', async () => {
    const form = mountForm(
      { isNewForm: false },
      {
        sync_direction: 'outbound',
        outbound_rules: [
          {
            trigger: { tags: ['vip'], statuses: [], priorities: [] },
            target: 'group/a',
            labels: [],
            sla_warn_mode: 'fixed',
            sla_warn_before: '30m'
          }
        ]
      }
    )

    const toggle = root.querySelector('[data-testid="toggle-outbound-rule"]')
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    form.setErrors({ 'outbound_rules[0].target': 'target required' })
    await settle()
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
  })

  it('toggles the header enabled switch through vee-validate', async () => {
    const form = mountForm()

    const headerSwitch = root.querySelector('[role="switch"]')
    expect(headerSwitch.getAttribute('aria-checked')).toBe('true')
    const headerLabel = root.querySelector(
      `label[id="${headerSwitch.getAttribute('aria-labelledby')}"]`
    )
    expect(headerLabel.textContent).toContain('globals.terms.enabled')
    headerSwitch.click()
    await settle()

    expect(form.values.enabled).toBe(false)
    expect(headerSwitch.getAttribute('aria-checked')).toBe('false')
  })

  it('hides the CA certificate while skipping TLS verification and keeps its value', async () => {
    const form = mountForm()

    expect(root.textContent).toContain('admin.integrations.github.caCert')
    switchField('admin.integrations.github.tlsInsecure').click()
    await settle()

    expect(form.values.tls_insecure).toBe(true)
    expect(root.textContent).not.toContain('admin.integrations.github.caCert')

    switchField('admin.integrations.github.tlsInsecure').click()
    await settle()

    expect(form.values.tls_insecure).toBe(false)
    expect(root.textContent).toContain('admin.integrations.github.caCert')
    expect(root.querySelector('textarea').value).toBe('-----BEGIN CERTIFICATE-----')
  })

  it('reveals conditional fields when their switches are toggled', async () => {
    const form = mountForm()

    expect(root.textContent).not.toContain('admin.integrations.closedStatus')
    switchField('admin.integrations.closeOnClose').click()
    await settle()
    expect(form.values.close_on_close).toBe(true)
    expect(root.textContent).toContain('admin.integrations.closedStatus')

    expect(root.querySelector('[data-testid="add-redaction-rule"]')).toBeNull()
    switchField('admin.integrations.redaction.enabled').click()
    await settle()
    expect(form.values.redaction_enabled).toBe(true)
    expect(root.querySelector('[data-testid="add-redaction-rule"]')).not.toBeNull()

    root.querySelector('[data-testid="add-redaction-rule"]').click()
    await settle()
    const ruleSwitch = root.querySelector('[data-testid="redaction-rule"] [role="switch"]')
    const ruleLabel = root.querySelector(
      `label[id="${ruleSwitch.getAttribute('aria-labelledby')}"]`
    )
    expect(ruleLabel.textContent).toContain('admin.integrations.redaction.rules.enabled')
    expect(ruleSwitch.getAttribute('aria-checked')).toBe('true')
  })

  it('submits the default webhook secret and the value of a hidden CA certificate', async () => {
    const form = mountForm()

    switchField('admin.integrations.github.tlsInsecure').click()
    await settle()

    const submitted = await new Promise((resolve) => {
      const submit = form.handleSubmit((values) => resolve({ ...values }))
      submit()
    })

    expect(submitted.tls_insecure).toBe(true)
    expect(submitted.ca_cert).toBe('-----BEGIN CERTIFICATE-----')
    expect(submitted.webhook_secret).toBe('')
  })

  it('switches direction blocks and digest sections from real form state', async () => {
    const form = mountForm()

    form.setFieldValue('sync_direction', 'outbound')
    await settle()
    expect(root.querySelector('#inboundBlock')).toBeNull()
    expect(root.querySelector('#outboundBlock')).not.toBeNull()

    form.setFieldValue('sync_direction', 'inbound')
    await settle()
    expect(root.querySelector('#inboundBlock')).not.toBeNull()
    expect(root.querySelector('#outboundBlock')).toBeNull()

    form.setFieldValue('reply_mode', 'digest')
    await settle()
    expect(root.querySelector('[data-testid="scion-digest-config"]')).not.toBeNull()
    expect(root.querySelector('[data-testid="digest-summary-error"]')).not.toBeNull()
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.aiProvider')

    form.setFieldValue('digest', {
      silence_minutes: 15,
      max_wait_minutes: 0,
      max_comments: 0,
      flush_on_close: false,
      flush_on_reopen: false,
      flush_labels: [],
      summary_mode: 'ai',
      ai_provider_id: 0,
      template: ''
    })
    await settle()
    expect(root.querySelector('[data-testid="digest-summary-error"]')).toBeNull()
    expect(root.textContent).toContain('admin.integrations.scion.digest.summary.silence')
    expect(root.textContent).toContain('admin.integrations.scion.digest.aiProvider')
  })
})
