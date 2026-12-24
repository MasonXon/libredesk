// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

vi.mock('@shared-ui/components/FormGrid.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
    }
  }
})

vi.mock('@shared-ui/components/SwitchField.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['title', 'description', 'checked', 'disabled'],
      emits: ['update:checked'],
      setup: (props, { emit }) => () =>
        h('div', [
          h('span', props.title),
          h(
            'button',
            {
              type: 'button',
              role: 'switch',
              'aria-label': props.title,
              'data-checked': String(!!props.checked),
              onClick: () => emit('update:checked', !props.checked)
            },
            props.title
          )
        ])
    }
  }
})

vi.mock('@/features/admin/ai/ToolHeadersField.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: () => () => h('div')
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

vi.mock('@shared-ui/components/ui/input/index.js', async () => {
  const { h } = await import('vue')
  return {
    Input: {
      props: ['modelValue'],
      setup: (props, { attrs }) => () => h('input', { ...attrs, value: props.modelValue ?? '' })
    }
  }
})

vi.mock('@shared-ui/components/ui/textarea/index.js', async () => {
  const { h } = await import('vue')
  return {
    Textarea: {
      props: ['modelValue'],
      setup: (props, { attrs }) => () =>
        h('textarea', { ...attrs, value: props.modelValue ?? '' })
    }
  }
})

vi.mock('@shared-ui/components/ui/select/index.js', async () => {
  const { h } = await import('vue')
  const passthrough = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: {
      props: ['modelValue'],
      setup: (props, { slots, attrs }) => () =>
        h('div', { ...attrs, 'data-value': props.modelValue }, slots.default?.())
    },
    SelectTrigger: passthrough(),
    SelectValue: passthrough(),
    SelectContent: passthrough(),
    SelectGroup: passthrough(),
    SelectItem: passthrough()
  }
})

vi.mock('@shared-ui/components/ui/tags-input', async () => {
  const { h } = await import('vue')
  const passthrough = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    TagsInput: {
      props: ['modelValue'],
      setup: (props, { slots, attrs }) => () =>
        h('div', { ...attrs, 'data-value': JSON.stringify(props.modelValue) }, slots.default?.())
    },
    TagsInputInput: passthrough('input'),
    TagsInputItem: passthrough(),
    TagsInputItemDelete: passthrough('button'),
    TagsInputItemText: passthrough('span')
  }
})

vi.mock('@shared-ui/components/ui/form/index.js', async () => {
  const { useField } = await import('vee-validate')
  const { h } = await import('vue')
  const passthrough = (tag = 'div') => ({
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
    FormControl: passthrough(),
    FormItem: passthrough(),
    FormLabel: passthrough('label'),
    FormDescription: passthrough('p'),
    FormMessage: passthrough('p')
  }
})

vi.mock('@shared-ui/components/ui/alert-dialog/index.js', async () => {
  const { h } = await import('vue')
  const passthrough = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    AlertDialog: passthrough(),
    AlertDialogAction: passthrough('button'),
    AlertDialogCancel: passthrough('button'),
    AlertDialogContent: passthrough(),
    AlertDialogDescription: passthrough('p'),
    AlertDialogFooter: passthrough(),
    AlertDialogHeader: passthrough(),
    AlertDialogTitle: passthrough('h2')
  }
})

import ToolForm from './ToolForm.vue'

const translations = {
  'globals.messages.create': 'Create',
  'globals.messages.save': 'Save',
  'globals.messages.required': 'Required',
  'globals.messages.maxLength': 'Must be at most {max} characters',
  'globals.messages.insertExample': 'Insert example',
  'globals.terms.name': 'Name',
  'globals.terms.key': 'Key',
  'globals.terms.url': 'URL',
  'globals.terms.description': 'Description',
  'globals.terms.header': 'Headers',
  'globals.terms.enabled': 'Enabled',
  'globals.terms.agentAccess': 'Agent access',
  'globals.terms.learnMore': 'Learn more',
  'admin.ai.tool.nameHint': 'Lowercase letters, numbers, underscores, and hyphens',
  'admin.ai.tool.method': 'Method',
  'admin.ai.tool.descriptionPlaceholder': 'What does this tool do?',
  'admin.ai.tool.descriptionHint': 'Shown to the model when choosing tools',
  'admin.ai.tool.headersHint': 'Headers sent with each request',
  'admin.ai.tool.headersInvalid': 'Both header key and value are required',
  'admin.ai.tool.parameters': 'Parameters',
  'admin.ai.tool.parametersHint': 'JSON schema for the tool inputs',
  'admin.ai.tool.parametersInvalid': 'Invalid JSON',
  'admin.ai.tool.requireVerification': 'Require verification',
  'admin.ai.tool.requireVerificationHint': 'Ask the customer to verify before running',
  'admin.ai.tool.redaction': 'Tool result redaction',
  'admin.ai.tool.redactionEnabled': 'Redact tool results',
  'admin.ai.tool.redactionEnabledHint': 'Mask sensitive data before the model sees it',
  'admin.ai.tool.redactionPreset': 'Preset',
  'admin.ai.tool.redactionPresetDefault': 'Default',
  'admin.ai.tool.redactionPresetCredentialsOnly': 'Credentials only',
  'admin.ai.tool.redactionPresetHint': 'Choose how much to mask',
  'admin.ai.tool.redactionTerms': 'Sensitive terms',
  'admin.ai.tool.redactionTermsHint': 'Literal terms to mask',
  'admin.ai.tool.redactionTermsPlaceholder': 'Add a term',
  'admin.ai.tool.availableInCopilot': 'Available in Copilot',
  'admin.ai.tool.availableInGenerateReply': 'Available in Generate reply',
  'admin.ai.tool.requireAgentApproval': 'Require agent approval',
  'admin.ai.tool.requireAgentApprovalHint': 'Agents approve before the tool runs',
  'admin.ai.tool.turnOffVerificationTitle': 'Turn off verification?',
  'admin.ai.tool.turnOffVerificationBody': 'The tool will run without verification.',
  'admin.ai.tool.turnOffVerificationEndpoint': 'The endpoint must validate requests itself.',
  'admin.ai.tool.keepVerificationOn': 'Keep verification on',
  'admin.ai.tool.turnOffVerification': 'Turn off verification'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

const validValues = {
  display_name: 'Lookup order',
  name: 'lookup_order',
  description: '',
  url: 'https://api.example.com/orders',
  method: 'GET',
  headers: [],
  parameters: '',
  enabled: true,
  requires_verification: true,
  copilot_enabled: false,
  generate_reply_enabled: false,
  requires_agent_approval: true
}

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountForm = async (initialValues) => {
  const submitForm = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(ToolForm, {
    initialValues,
    isEditing: true,
    submitForm
  })
  app.use(i18n)
  app.mount(host)
  await settle()
  return submitForm
}

const submit = async (submitForm) => {
  host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(submitForm).toHaveBeenCalled())
  return submitForm.mock.calls[0][0]
}

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('ToolForm redaction', () => {
  it('keeps saved preset and terms when redaction is turned off and saved', async () => {
    const submitForm = await mountForm({
      ...validValues,
      redaction: { enabled: true, preset: 'credentials_only', terms: ['Acme Corp'] }
    })
    const toggle = host.querySelector('button[aria-label="Redact tool results"]')
    expect(toggle.getAttribute('data-checked')).toBe('true')
    expect(host.querySelector('[data-value="credentials_only"]')).not.toBeNull()

    toggle.click()
    await settle()
    expect(toggle.getAttribute('data-checked')).toBe('false')
    expect(host.querySelector('[data-value="credentials_only"]')).toBeNull()

    const payload = await submit(submitForm)
    expect(payload.redaction).toEqual({
      enabled: false,
      preset: 'credentials_only',
      terms: ['Acme Corp']
    })
  })

  it('falls back to a valid preset and terms array for malformed stored redaction', async () => {
    const submitForm = await mountForm({
      ...validValues,
      redaction: { enabled: true, preset: 'bogus', terms: 'Acme Corp' }
    })
    expect(host.querySelector('[data-value="default"]')).not.toBeNull()

    const payload = await submit(submitForm)
    expect(payload.redaction).toEqual({
      enabled: true,
      preset: 'default',
      terms: []
    })
  })
})
