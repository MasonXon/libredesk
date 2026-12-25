// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive } from 'vue'
import { createI18n } from 'vue-i18n'

const formFieldCalls = vi.hoisted(() => ({ handleChange: vi.fn(), values: {} }))

const translations = {
  'admin.integrations.rules.card': '规则 {number}',
  'admin.integrations.rules.trigger': () => '触发条件',
  'admin.integrations.rules.actions': () => '执行动作',
  'admin.integrations.outbound.slaWarnMode': () => 'SLA 提醒时间来源',
  'admin.integrations.outbound.slaWarnMode.fixed': () => '固定提前量',
  'admin.integrations.outbound.slaWarnMode.auto': () => '跟随 SLA 策略',
  'admin.integrations.outbound.slaWarnBefore': () => 'SLA 提前提醒',
  'admin.integrations.scion.digest.or': 'OR',
  'admin.integrations.scion.digest.off': 'Off',
  'admin.integrations.scion.digest.summary.silence': 'Silence {n} min',
  'admin.integrations.scion.digest.summary.maxWait': 'Max wait {n} min',
  'admin.integrations.scion.digest.summary.maxComments': 'Comments ≥ {n}',
  'admin.integrations.scion.digest.summary.close': 'Issue closes',
  'admin.integrations.scion.digest.summary.reopen': 'Issue reopens',
  'admin.integrations.scion.digest.summary.label': 'Labels: {labels}',
  'admin.integrations.scion.digest.summary.none': 'No triggers enabled',
  'admin.integrations.scion.digest.summary.noneHint': 'Enable at least one trigger'
}
const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  messages: { 'zh-CN': translations }
})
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
            'data-testid': 'switch-toggle',
            'aria-label': props.title,
            'data-checked': String(props.checked),
            onClick: () => emit('update:checked', !props.checked)
          },
          'toggle'
        )
      ])
  }
}))
vi.mock('@shared-ui/components/ui/alert-dialog', () => {
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    AlertDialog: container(),
    AlertDialogContent: container(),
    AlertDialogHeader: container(),
    AlertDialogFooter: container(),
    AlertDialogTitle: container('h2'),
    AlertDialogDescription: container('p'),
    AlertDialogAction: container('button'),
    AlertDialogCancel: container('button')
  }
})
vi.mock('@shared-ui/components/ui/badge', () => ({
  Badge: {
    setup: (_, { slots, attrs }) => () => h('span', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/form', () => {
  const getFieldValue = (values, name) => {
    if (!name) return undefined
    return name
      .replace(/\[(\d+)\]/g, '.$1')
      .split('.')
      .reduce((value, key) => (value == null ? undefined : value[key]), values)
  }
  return {
    FormField: {
      props: ['name'],
      setup: (props, { slots }) => () => {
        const value = getFieldValue(formFieldCalls.values, props.name)
        return slots.default?.({
          componentField: { modelValue: value },
          value,
          handleChange: formFieldCalls.handleChange
        })
      }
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
  }
})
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

const createForm = (values) =>
  reactive({
    values,
    setFieldValue: vi.fn()
  })
let app

const mountForm = (form, props = {}) => {
  formFieldCalls.values = form.values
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
  app.use(i18n)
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
  it('renders a localized rule title in zh-CN', () => {
    const root = mountForm(createForm({
      sync_direction: 'outbound',
      outbound_rules: [{
        trigger: { tags: ['vip'], statuses: [], priorities: [] },
        target: 'group/project',
        labels: [],
        sla_warn_mode: 'fixed',
        sla_warn_before: '30m'
      }],
      redaction_enabled: false,
      close_on_close: false
    }))

    expect(root.textContent).toContain('规则 1')
  })

  it('keeps outbound rules directly inside the sync section without a middle border', () => {
    const root = mountForm(createForm({
      sync_direction: 'outbound',
      outbound_rules: [{
        trigger: { tags: ['vip'], statuses: [], priorities: [] },
        target: 'group/project',
        labels: [],
        sla_warn_mode: 'fixed',
        sla_warn_before: '30m'
      }],
      redaction_enabled: false,
      close_on_close: false
    }))

    const ruleList = root.querySelector('[data-testid="outbound-rule-list"]')
    expect(ruleList).not.toBeNull()
    expect(ruleList.classList.contains('border')).toBe(false)
    expect(ruleList.closest('section').classList.contains('border')).toBe(true)
    for (let element = ruleList.parentElement; element && element !== ruleList.closest('section'); element = element.parentElement) {
      expect(element.classList.contains('border')).toBe(false)
    }
    expect(ruleList.querySelector('[data-testid="outbound-rule"]').classList.contains('border')).toBe(true)
  })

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
    expect(root.textContent).toContain('admin.integrations.inbound.syncComments')
    expect(root.textContent).toContain('admin.integrations.mailCustomer')
  })

  it('keeps comment sync controls available in the outbound direction', () => {
    const root = mountForm(createForm({
      sync_direction: 'outbound',
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.textContent).toContain('admin.integrations.direction.outbound')
    expect(root.textContent).toContain('admin.integrations.inbound.syncComments')
    expect(root.textContent).toContain('admin.integrations.mailCustomer')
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
    expect(root.textContent).toContain('admin.integrations.outbound.rules')
    expect(root.querySelector('[data-testid="add-outbound-rule"]')).not.toBeNull()
    expect(root.textContent).not.toContain('admin.integrations.inboxId')
    expect(root.textContent).not.toContain('admin.integrations.inbound.labels')
    expect(root.textContent).not.toContain('admin.integrations.sync.projects')
  })

  it('renders outbound rule targets as free text without the shared scope', () => {
    const root = mountForm(createForm({
      sync_direction: 'outbound',
      outbound_rules: [{ trigger: { tags: [], statuses: [], priorities: [] }, target: 'group/project', labels: [], sla_warn_mode: 'fixed', sla_warn_before: '30m' }],
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.querySelectorAll('[data-testid="outbound-rule"]')).toHaveLength(1)
    expect(root.textContent).not.toContain('admin.integrations.sync.projects')
    expect(root.querySelector('input[placeholder="group/project"]')).not.toBeNull()
  })

  it('uses the GitHub repository placeholder for the outbound target', () => {
    const root = mountForm(
      createForm({
        sync_direction: 'outbound',
        outbound_rules: [{ trigger: { tags: [], statuses: [], priorities: [] }, target: 'owner/repo', labels: [], sla_warn_mode: 'fixed', sla_warn_before: '30m' }],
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

  it('shows the reply sync switch only for Scion', () => {
    formFieldCalls.handleChange.mockClear()
    const scionRoot = mountForm(
      createForm({ sync_direction: 'inbound', redaction_enabled: false, sync_replies: false }),
      { provider: 'scion' }
    )
    expect(scionRoot.textContent).toContain('admin.integrations.scion.syncReplies')
    expect(scionRoot.textContent).toContain(
      'admin.integrations.scion.syncReplies.description'
    )
    const syncReplies = scionRoot.querySelector(
      '[aria-label="admin.integrations.scion.syncReplies"]'
    )
    expect(syncReplies.dataset.checked).toBe('false')
    syncReplies.click()
    expect(formFieldCalls.handleChange).toHaveBeenCalledWith(true)

    app.unmount()
    const gitlabRoot = mountForm(createForm({ sync_direction: 'inbound', redaction_enabled: false }), {
      provider: 'gitlab'
    })
    expect(gitlabRoot.textContent).not.toContain('admin.integrations.scion.syncReplies')

    app.unmount()
    const githubRoot = mountForm(
      createForm({ sync_direction: 'inbound', redaction_enabled: false }),
      { provider: 'github' }
    )
    expect(githubRoot.textContent).not.toContain('admin.integrations.scion.syncReplies')
  })
})

describe('IntegrationForm outbound rules', () => {
  const outboundValues = {
    sync_direction: 'outbound',
    redaction_enabled: false,
    close_on_close: false,
    sla_warn_mode: 'fixed',
    outbound_rules: [
      { trigger: { tags: ['vip'], statuses: [], priorities: [] }, target: 'group/a', labels: ['bug'], sla_warn_mode: 'fixed', sla_warn_before: '30m' },
      { trigger: { tags: [], statuses: ['Open'], priorities: [] }, target: 'group/b', labels: [], sla_warn_mode: 'fixed', sla_warn_before: '30m' }
    ]
  }

  it('renders one card per outbound rule', () => {
    const root = mountForm(createForm(outboundValues))
    expect(root.querySelectorAll('[data-testid="outbound-rule"]')).toHaveLength(2)
    expect(root.textContent).toContain('admin.integrations.outbound.trigger.tags')
    expect(root.textContent).toContain('admin.integrations.outbound.target')
    expect(root.textContent).toContain('触发条件')
    expect(root.textContent).toContain('执行动作')
    expect(root.textContent).toContain('SLA 提醒时间来源')
    expect(root.textContent).toContain('SLA 提前提醒')
  })

  it('adds and removes rules through the form', () => {
    const form = createForm(outboundValues)
    const root = mountForm(form)

    root.querySelector('[data-testid="add-outbound-rule"]').click()
    expect(form.setFieldValue).toHaveBeenCalledWith('outbound_rules', [
      ...outboundValues.outbound_rules,
      {
        trigger: { tags: [], statuses: [], priorities: [] },
        target: '',
        labels: [],
        sla_warn_mode: 'fixed',
        sla_warn_before: '30m'
      }
    ])

    form.setFieldValue.mockClear()
    root.querySelectorAll('[data-testid="remove-outbound-rule"]')[0].click()
    expect(form.setFieldValue).toHaveBeenCalledWith('outbound_rules', [outboundValues.outbound_rules[1]])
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

describe('IntegrationForm redaction rules', () => {
  const rules = [
    { pattern: 'ticket-\\d+', replacement: '#', enabled: true },
    { pattern: 'secret', replacement: '', enabled: false }
  ]

  const baseValues = {
    sync_direction: 'inbound',
    redaction_enabled: true,
    redaction_mode: 'terms',
    redaction_rules: rules,
    close_on_close: false,
    sla_warn_mode: 'fixed'
  }

  it('renders one row per rule', () => {
    const root = mountForm(createForm(baseValues), { defaultRedactionRules: rules })
    expect(root.querySelectorAll('[data-testid="redaction-rule"]')).toHaveLength(2)
    expect(root.textContent).toContain('admin.integrations.redaction.rules')
  })

  it('adds and removes rules through the form', () => {
    const form = createForm(baseValues)
    const root = mountForm(form, { defaultRedactionRules: rules })

    root.querySelector('[data-testid="add-redaction-rule"]').click()
    expect(form.setFieldValue).toHaveBeenCalledWith('redaction_rules', [
      ...rules,
      { pattern: '', replacement: '', enabled: true }
    ])

    form.setFieldValue.mockClear()
    root.querySelector('[data-testid="remove-redaction-rule"]').click()
    expect(form.setFieldValue).toHaveBeenCalledWith('redaction_rules', [rules[1]])
  })

  it('toggles a rule through the form field', () => {
    formFieldCalls.handleChange.mockClear()
    const root = mountForm(createForm(baseValues), { defaultRedactionRules: rules })

    root.querySelector('[data-testid="redaction-rule"] [data-testid="switch-toggle"]').click()
    expect(formFieldCalls.handleChange).toHaveBeenCalledWith(false)
  })

  it('resets to the defaults after confirming', async () => {
    const defaults = [
      { pattern: 'email', replacement: '[email]', enabled: true },
      { pattern: 'ip', replacement: '[ip]', enabled: true }
    ]
    const form = createForm(baseValues)
    const root = mountForm(form, { defaultRedactionRules: defaults })

    root.querySelector('[data-testid="reset-redaction-rules"]').click()
    await settle()
    root.querySelector('[data-testid="confirm-reset-redaction-rules"]').click()

    expect(form.setFieldValue).toHaveBeenCalledWith('redaction_rules', defaults)
    expect(form.setFieldValue.mock.calls[0][1]).not.toBe(defaults)
  })

  it('shows a non-blocking hint when no rule is enabled', () => {
    const root = mountForm(
      createForm({
        ...baseValues,
        redaction_rules: [{ pattern: 'secret', replacement: '', enabled: false }]
      }),
      { defaultRedactionRules: rules }
    )

    expect(root.textContent).toContain('admin.integrations.redaction.rules.empty')
  })
})

describe('IntegrationForm Scion reply strategy', () => {
  const digestValues = {
    silence_minutes: 30,
    max_wait_minutes: 240,
    max_comments: 10,
    flush_on_close: true,
    flush_on_reopen: false,
    flush_labels: [],
    summary_mode: 'template',
    ai_provider_id: 0,
    template: ''
  }

  const scionValues = (overrides = {}) => ({
    sync_direction: 'inbound',
    redaction_enabled: false,
    close_on_close: false,
    sla_warn_mode: 'fixed',
    sync_replies: false,
    reply_mode: 'immediate',
    digest: { ...digestValues },
    ...overrides
  })

  it('renders the reply mode instead of the mail-customer switch for Scion', () => {
    const root = mountForm(createForm(scionValues()), { provider: 'scion' })
    expect(root.textContent).toContain('admin.integrations.scion.replyMode')
    expect(root.textContent).toContain('admin.integrations.scion.replyMode.immediate')
    expect(root.textContent).toContain('admin.integrations.scion.replyMode.manual')
    expect(root.textContent).toContain('admin.integrations.scion.replyMode.digest')
    expect(root.textContent).not.toContain('admin.integrations.mailCustomer')
    expect(root.querySelector('[data-testid="scion-digest-config"]')).toBeNull()
  })

  it('keeps the mail-customer switch for GitLab and GitHub', () => {
    const gitlabRoot = mountForm(createForm(scionValues()), { provider: 'gitlab' })
    expect(gitlabRoot.textContent).toContain('admin.integrations.mailCustomer')
    expect(gitlabRoot.textContent).not.toContain('admin.integrations.scion.replyMode')
    app.unmount()

    const githubRoot = mountForm(createForm(scionValues()), { provider: 'github' })
    expect(githubRoot.textContent).toContain('admin.integrations.mailCustomer')
    expect(githubRoot.textContent).not.toContain('admin.integrations.scion.replyMode')
  })

  it('shows digest settings only in digest mode', async () => {
    const form = createForm(scionValues({ reply_mode: 'digest' }))
    const root = mountForm(form, { provider: 'scion' })

    expect(root.querySelector('[data-testid="scion-digest-config"]')).not.toBeNull()
    expect(root.textContent).toContain('admin.integrations.scion.digest.title')
    expect(root.textContent).toContain('admin.integrations.scion.digest.anyTrigger')
    expect(root.textContent).toContain('admin.integrations.scion.digest.currentSummary')
    expect(root.textContent).toContain('admin.integrations.scion.digest.triggers')
    expect(root.querySelector('[data-testid="digest-section-auto"]').textContent).toContain(
      'admin.integrations.scion.digest.section.auto'
    )
    expect(root.querySelector('[data-testid="digest-section-events"]').textContent).toContain(
      'admin.integrations.scion.digest.section.events'
    )
    expect(root.querySelector('[data-testid="digest-section-content"]')).not.toBeNull()
    expect(root.textContent).toContain('admin.integrations.scion.digest.section.content')
    expect(root.querySelector('[data-testid="digest-or"]').textContent).toContain('OR')
    expect(root.textContent).toContain('admin.integrations.scion.digest.silenceMinutes')
    expect(root.textContent).toContain('admin.integrations.scion.digest.maxWaitMinutes')
    expect(root.textContent).toContain('admin.integrations.scion.digest.maxComments')
    expect(root.textContent).toContain('admin.integrations.scion.digest.flushOnClose')
    expect(root.textContent).toContain('admin.integrations.scion.digest.flushOnReopen')
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.flushOnStateChange')
    expect(root.querySelector('[data-testid="digest-flush-on-reopen"]')).not.toBeNull()
    expect(root.textContent).toContain('admin.integrations.scion.digest.flushLabels')
    expect(root.textContent).toContain('admin.integrations.scion.digest.summaryMode')
    expect(root.textContent).toContain('admin.integrations.scion.digest.template')
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.aiProvider')

    const summary = root.querySelector('[data-testid="digest-trigger-summary"]')
    expect(summary.textContent).toContain('Silence 30 min')
    expect(summary.textContent).toContain('Max wait 240 min')
    expect(summary.textContent).toContain('Comments ≥ 10')
    expect(summary.textContent).toContain('Issue closes')
    expect(summary.textContent).not.toContain('Issue reopens')
    expect(root.querySelector('[data-testid="digest-silence-off"]')).toBeNull()
    expect(root.querySelector('[data-testid="digest-max-wait-off"]')).toBeNull()
    expect(root.querySelector('[data-testid="digest-max-comments-off"]')).toBeNull()

    form.values.digest.flush_on_close = false
    form.values.digest.flush_on_reopen = true
    await settle()
    expect(summary.textContent).toContain('Issue reopens')
    expect(summary.textContent).not.toContain('Issue closes')

    form.values.reply_mode = 'manual'
    await settle()
    expect(root.querySelector('[data-testid="scion-digest-config"]')).toBeNull()
  })

  it('shows Off badges and omits zero triggers from the summary', () => {
    const form = createForm(
      scionValues({
        reply_mode: 'digest',
        digest: {
          ...digestValues,
          silence_minutes: 0,
          max_wait_minutes: 0,
          max_comments: 0,
          flush_on_close: false,
          flush_on_reopen: true
        }
      })
    )
    const root = mountForm(form, { provider: 'scion' })

    expect(root.querySelector('[data-testid="digest-silence-off"]').textContent).toContain('Off')
    expect(root.querySelector('[data-testid="digest-max-wait-off"]').textContent).toContain('Off')
    expect(root.querySelector('[data-testid="digest-max-comments-off"]').textContent).toContain(
      'Off'
    )
    const summary = root.querySelector('[data-testid="digest-trigger-summary"]')
    expect(summary.textContent).toContain('Issue reopens')
    expect(summary.textContent).not.toContain('Silence')
    expect(summary.textContent).not.toContain('Max wait')
    expect(summary.textContent).not.toContain('Comments ≥')
    expect(summary.textContent).not.toContain('Issue closes')
  })

  it('shows the summary error state when every digest trigger is off', () => {
    const form = createForm(
      scionValues({
        reply_mode: 'digest',
        digest: {
          ...digestValues,
          silence_minutes: 0,
          max_wait_minutes: 0,
          max_comments: 0,
          flush_on_close: false,
          flush_on_reopen: false,
          flush_labels: []
        }
      })
    )
    const root = mountForm(form, { provider: 'scion' })

    const error = root.querySelector('[data-testid="digest-summary-error"]')
    expect(error).not.toBeNull()
    expect(error.textContent).toContain('No triggers enabled')
    expect(error.textContent).toContain('Enable at least one trigger')
  })

  it('shows the AI provider select only when AI summary is selected', async () => {
    const form = createForm(
      scionValues({ reply_mode: 'digest', digest: { ...digestValues, summary_mode: 'ai' } })
    )
    const root = mountForm(form, {
      provider: 'scion',
      aiProviders: [{ id: 9, name: 'Summary provider' }]
    })

    expect(root.textContent).toContain('admin.integrations.scion.digest.aiProvider')
    expect(root.textContent).toContain('Summary provider')

    form.values.digest.summary_mode = 'template'
    await settle()
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.aiProvider')
  })
})
