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
      slots.default?.({ componentField: { modelValue: '' }, handleChange: () => {} })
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

import IntegrationForm from './IntegrationForm.vue'

const createForm = (values) => reactive({ values })
let app

const mountForm = (form) => {
  app = createApp(IntegrationForm, {
    form,
    provider: 'gitlab',
    isNewForm: true,
    hasToken: false,
    aiProviders: [],
    webhookUrl: ''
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

describe('IntegrationForm directions', () => {
  it('renders both direction cards and hides their fields while disabled', () => {
    const root = mountForm(createForm({
      inbound_enabled: false,
      outbound_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.textContent).toContain('admin.integrations.direction.inbound')
    expect(root.textContent).toContain('admin.integrations.direction.outbound')
    expect(root.textContent).not.toContain('admin.integrations.inboxId')
    expect(root.textContent).not.toContain('admin.integrations.outbound.triggerTag')
  })

  it('shows inbound and outbound fields after their switches are enabled', async () => {
    const form = createForm({
      inbound_enabled: false,
      outbound_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    })
    const root = mountForm(form)

    form.values.inbound_enabled = true
    form.values.outbound_enabled = true
    await settle()

    expect(root.textContent).toContain('admin.integrations.inboxId')
    expect(root.textContent).toContain('admin.integrations.github.baselineOnFirstRun')
    expect(root.textContent).toContain('admin.integrations.outbound.triggerTag')
    expect(root.textContent).toContain('admin.integrations.outbound.labels')
    expect(root.textContent).not.toContain('admin.integrations.closedStatus')

    form.values.close_on_close = true
    await settle()
    expect(root.textContent).toContain('admin.integrations.closedStatus')
  })
})
