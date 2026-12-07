// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive } from 'vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key) => key }) }))
vi.mock('@shared-ui/components/FormGrid.vue', () => ({
  default: {
    setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/SwitchField.vue', () => ({
  default: {
    props: ['title', 'description'],
    setup: (props, { attrs }) => () => h('div', attrs, [props.title, props.description])
  }
}))
vi.mock('@shared-ui/components/ui/badge', () => ({
  Badge: {
    setup: (_, { slots, attrs }) => () => h('span', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/form', () => ({
  FormField: {
    setup: (_, { slots }) => () =>
      slots.default?.({
        componentField: { modelValue: '' },
        value: '',
        handleChange: () => {}
      })
  },
  FormItem: {
    setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
  },
  FormLabel: {
    setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
  },
  FormControl: {
    setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
  },
  FormDescription: {
    setup: (_, { slots, attrs }) => () => h('p', attrs, slots.default?.())
  },
  FormMessage: {
    setup: () => () => null
  }
}))
vi.mock('@shared-ui/components/ui/input', () => ({
  Input: {
    setup: (_, { attrs }) => () => h('input', attrs)
  }
}))
vi.mock('@shared-ui/components/ui/label', () => ({
  Label: {
    setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/textarea', () => ({
  Textarea: {
    setup: (_, { attrs }) => () => h('textarea', attrs)
  }
}))
vi.mock('@shared-ui/components/ui/select', () => {
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: container(),
    SelectContent: container(),
    SelectGroup: container(),
    SelectItem: container(),
    SelectTrigger: container('button'),
    SelectValue: container('span')
  }
})
vi.mock('@shared-ui/components/ui/tags-input', () => {
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    TagsInput: container(),
    TagsInputInput: container('input'),
    TagsInputItem: container(),
    TagsInputItemDelete: container('button'),
    TagsInputItemText: container('span')
  }
})
vi.mock('@/components/button/CopyButton.vue', () => ({
  default: { setup: () => () => null }
}))
vi.mock('@/components/combobox/SelectTagCombobox.vue', () => ({
  default: { setup: () => () => h('div') }
}))

import IntegrationForm from './IntegrationForm.vue'

const createForm = (values) => reactive({ values })
let app

const mountForm = (form, props = {}) => {
  app = createApp(IntegrationForm, {
    form,
    provider: 'gitlab',
    isNewForm: false,
    hasToken: false,
    aiProviders: [],
    statuses: [{ id: 1, name: 'Open', category: 'open' }],
    webhookUrl: 'https://desk.example.com/webhooks/integrations/gitlab/1',
    directionAmbiguous: false,
    ...props
  })
  app.config.globalProperties.$t = (key) => key
  const root = document.createElement('div')
  app.mount(root)
  return root
}

const settle = async () => {
  await nextTick()
  await nextTick()
}

afterEach(() => {
  app?.unmount()
  app = undefined
})

describe('IntegrationForm layout', () => {
  it('renders exactly the connection, sync and redaction sections', () => {
    const root = mountForm(createForm({
      sync_direction: 'inbound',
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.textContent).toContain('admin.integrations.connection')
    expect(root.textContent).toContain('admin.integrations.sync')
    expect(root.textContent).toContain('admin.integrations.redaction')
    expect(root.textContent).not.toContain('admin.integrations.inboundWebhook')
    expect(root.querySelectorAll('section')).toHaveLength(3)
  })
})

describe('IntegrationForm directions', () => {
  it('renders only the inbound parameter group for the inbound direction', () => {
    const root = mountForm(createForm({
      sync_direction: 'inbound',
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.textContent).toContain('admin.integrations.direction.inbound')
    expect(root.textContent).toContain('admin.integrations.inboxId')
    expect(root.textContent).toContain('admin.integrations.inbound.labels')
    expect(root.textContent).toContain('admin.integrations.inbound.openedStatus')
    expect(root.textContent).toContain('admin.integrations.sync.projects')
    expect(root.textContent).not.toContain('admin.integrations.outbound.trigger')
    expect(root.textContent).not.toContain('admin.integrations.outbound.labels')
    expect(root.textContent).not.toContain('admin.integrations.outbound.target')
  })

  it('switches to the outbound parameter group when the direction changes', async () => {
    const form = createForm({
      sync_direction: 'inbound',
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    })
    const root = mountForm(form)

    expect(root.textContent).toContain('admin.integrations.inboxId')

    form.values.sync_direction = 'outbound'
    await settle()

    expect(root.textContent).toContain('admin.integrations.direction.outbound')
    expect(root.textContent).toContain('admin.integrations.outbound.trigger')
    expect(root.textContent).toContain('admin.integrations.outbound.trigger.tags')
    expect(root.textContent).toContain('admin.integrations.outbound.trigger.statuses')
    expect(root.textContent).toContain('admin.integrations.outbound.trigger.priorities')
    expect(root.textContent).toContain('admin.integrations.outbound.target')
    expect(root.textContent).toContain('admin.integrations.outbound.labels')
    expect(root.textContent).toContain('admin.integrations.slaWarnMode')
    expect(root.textContent).not.toContain('admin.integrations.inboxId')
    expect(root.textContent).not.toContain('admin.integrations.inbound.labels')
    expect(root.textContent).not.toContain('admin.integrations.sync.projects')
  })

  it('renders the outbound target as free text without the shared scope', () => {
    const root = mountForm(createForm({
      sync_direction: 'outbound',
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.textContent).toContain('admin.integrations.outbound.target')
    expect(root.textContent).not.toContain('admin.integrations.sync.projects')
    expect(root.querySelector('input[placeholder="group/project"]')).not.toBeNull()
  })

  it('uses the GitHub repository placeholder for the outbound target', () => {
    const root = mountForm(
      createForm({
        sync_direction: 'outbound',
        redaction_enabled: false,
        close_on_close: false,
        sla_warn_mode: 'fixed'
      }),
      { provider: 'github' }
    )

    expect(root.querySelector('input[placeholder="owner/repo"]')).not.toBeNull()
  })

  it('shows the closed status only when closing on issue close is on', async () => {
    const form = createForm({
      sync_direction: 'inbound',
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    })
    const root = mountForm(form)

    expect(root.textContent).not.toContain('admin.integrations.closedStatus')

    form.values.close_on_close = true
    await settle()
    expect(root.textContent).toContain('admin.integrations.closedStatus')
  })

  it('shows the ambiguous direction hint', () => {
    const root = mountForm(
      createForm({ sync_direction: 'inbound', redaction_enabled: false }),
      { directionAmbiguous: true }
    )
    expect(root.textContent).toContain('admin.integrations.direction.ambiguous')
  })

  it('renders the GitHub base URL and the shared mail-customer switch', () => {
    const root = mountForm(
      createForm({
        sync_direction: 'inbound',
        redaction_enabled: false,
        close_on_close: false,
        sla_warn_mode: 'fixed'
      }),
      { provider: 'github' }
    )

    expect(root.textContent).toContain('admin.integrations.github.baseURL')
    expect(root.textContent).toContain('admin.integrations.mailCustomer')
  })
})

describe('IntegrationForm redaction', () => {
  it('reveals the mode and the mode-specific fields only when redaction is on', async () => {
    const form = createForm({
      sync_direction: 'inbound',
      redaction_enabled: false,
      redaction_mode: 'terms',
      close_on_close: false,
      sla_warn_mode: 'fixed'
    })
    const root = mountForm(form)

    expect(root.textContent).not.toContain('admin.integrations.redaction.mode')
    expect(root.textContent).not.toContain('admin.integrations.redaction.terms')

    form.values.redaction_enabled = true
    await settle()

    expect(root.textContent).toContain('admin.integrations.redaction.mode')
    expect(root.textContent).toContain('admin.integrations.redaction.terms')
    expect(root.textContent).not.toContain('admin.integrations.redaction.mode.description')
    expect(root.textContent).not.toContain('admin.integrations.aiRedaction.provider')
    expect(root.textContent).not.toContain('admin.integrations.redaction.prompt')

    form.values.redaction_mode = 'ai'
    await settle()

    expect(root.textContent).toContain('admin.integrations.aiRedaction.provider')
    expect(root.textContent).toContain('admin.integrations.redaction.mode.description')
    expect(root.textContent).toContain('admin.integrations.redaction.prompt')
    expect(root.textContent).not.toContain('admin.integrations.redaction.terms')

    form.values.redaction_enabled = false
    await settle()
    expect(root.textContent).not.toContain('admin.integrations.redaction.mode')
  })
})
