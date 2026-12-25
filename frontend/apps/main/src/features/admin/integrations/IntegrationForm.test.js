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
vi.mock('@shared-ui/components/ui/switch', () => ({
  Switch: {
    props: ['checked', 'disabled'],
    emits: ['update:checked'],
    setup: (props, { attrs, emit }) => () =>
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'switch-toggle',
          'data-checked': String(Boolean(props.checked)),
          'aria-labelledby': attrs['aria-labelledby'],
          disabled: props.disabled,
          onClick: () => emit('update:checked', !props.checked)
        },
        'toggle'
      )
  }
}))
vi.mock('@shared-ui/components/ui/tooltip', () => {
  const wrapper = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Tooltip: wrapper(),
    TooltipTrigger: wrapper('span'),
    TooltipContent: {
      setup: (_, { slots, attrs }) => () =>
        h('span', { ...attrs, 'data-testid': 'tooltip-content' }, slots.default?.())
    }
  }
})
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
    props: ['modelValue'],
    setup: (props, { attrs }) => () =>
      h('input', { ...attrs, value: props.modelValue ?? '' })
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
  default: {
    props: ['text', 'variant', 'size', 'showText', 'disabled'],
    setup: () => () => null
  }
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
    const outboundBlock = root.querySelector('#outboundBlock')
    expect(outboundBlock.classList.contains('border')).toBe(true)
    expect(outboundBlock.classList.contains('bg-muted')).toBe(true)
    expect(ruleList.parentElement).toBe(outboundBlock)
    expect(ruleList.closest('section').classList.contains('border')).toBe(true)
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
    expect(root.textContent).toContain('admin.integrations.connection.description')
    expect(root.textContent).toContain('admin.integrations.sync.description')
    expect(root.textContent).toContain('admin.integrations.redaction.description')
    expect(root.textContent).not.toContain('admin.integrations.inboundWebhook')
    expect(root.querySelectorAll('section')).toHaveLength(3)
  })
})

describe('IntegrationForm connection and grouping', () => {
  const baseValues = {
    name: 'Scion',
    enabled: true,
    base_url: 'https://scion.example.com',
    api_token: '',
    sync_direction: 'inbound',
    redaction_enabled: false,
    close_on_close: false,
    tls_insecure: false,
    ca_cert: ''
  }

  it('puts the enabled switch in the connection header instead of the field grid', () => {
    formFieldCalls.handleChange.mockClear()
    const root = mountForm(createForm({ ...baseValues }), { provider: 'scion' })

    const header = root.querySelector('section > div')
    const headerSwitch = header.querySelector('[data-testid="switch-toggle"]')
    expect(headerSwitch).not.toBeNull()
    const label = [...header.querySelectorAll('label')].find(
      (element) => element.id === headerSwitch.getAttribute('aria-labelledby')
    )
    expect(label.textContent).toContain('globals.terms.enabled')

    const connectionGrid = root.querySelector('section .settings-grid')
    expect(connectionGrid.querySelector('[data-testid="switch-toggle"]')).toBeNull()
    expect(connectionGrid.firstElementChild.classList.contains('col-span-full')).toBe(true)

    headerSwitch.click()
    expect(formFieldCalls.handleChange).toHaveBeenCalledWith(false)
  })

  it('hides the CA certificate field while TLS verification is skipped', async () => {
    const form = createForm({ ...baseValues })
    const root = mountForm(form, { provider: 'scion' })

    expect(root.textContent).toContain('admin.integrations.tls.description')
    expect(root.textContent).toContain('admin.integrations.github.caCert')

    form.values.tls_insecure = true
    await settle()
    expect(root.textContent).not.toContain('admin.integrations.github.caCert')

    form.values.tls_insecure = false
    await settle()
    expect(root.textContent).toContain('admin.integrations.github.caCert')
  })

  it('shows the webhook URL before the greyed, masked secret on edit', () => {
    const root = mountForm(createForm({ ...baseValues }), {
      provider: 'scion',
      webhookUrl: 'https://desk.example.com/webhooks/integrations/scion/7',
      webhookSecret: '0123456789abcdef0123456789abcdef'
    })

    const readonlyInputs = [...root.querySelectorAll('input[readonly]')]
    const secret = '0123456789abcdef0123456789abcdef'
    expect(readonlyInputs).toHaveLength(2)
    expect(readonlyInputs[0].value).toBe(
      'https://desk.example.com/webhooks/integrations/scion/7'
    )
    expect(readonlyInputs[1].value).toBe('\u2022'.repeat(16))
    expect(readonlyInputs[1].value).not.toBe(secret)
    expect(readonlyInputs[1].type).toBe('password')
    for (const input of readonlyInputs) {
      expect(input.classList.contains('font-mono')).toBe(true)
      expect(input.classList.contains('bg-muted')).toBe(true)
      expect(input.classList.contains('text-muted-foreground')).toBe(true)
      expect(input.classList.contains('cursor-default')).toBe(true)
    }
    expect(root.textContent).toContain('admin.integrations.webhookSecret.description')
  })

  it('shows after-save placeholders for the webhook URL and secret on create', () => {
    const root = mountForm(createForm({ ...baseValues }), {
      provider: 'scion',
      isNewForm: true
    })

    expect(root.textContent).toContain('admin.integrations.webhookUrlAfterSave')
    expect(root.textContent).toContain('admin.integrations.webhookSecret.afterSave')
    expect(root.querySelectorAll('input[readonly]')).toHaveLength(0)
  })

  it('aligns the base URL and access token labels with the stored badge', () => {
    const root = mountForm(createForm({ ...baseValues }), {
      provider: 'scion',
      hasToken: true
    })

    const labels = [...root.querySelectorAll('label')]
    const baseURLLabel = labels.find((element) =>
      element.textContent.includes('admin.integrations.scion.baseURL')
    )
    const tokenLabel = labels.find((element) =>
      element.textContent.includes('admin.integrations.scion.token')
    )
    expect(baseURLLabel.parentElement.classList.contains('min-h-5')).toBe(true)
    expect(tokenLabel.parentElement.classList.contains('min-h-5')).toBe(true)
    expect(tokenLabel.parentElement.textContent).toContain('admin.integrations.hasToken')
    expect(root.querySelector('input[type="url"]').classList.contains('h-9')).toBe(true)
    expect(root.querySelector('input[type="password"]').classList.contains('h-9')).toBe(
      true
    )
  })

  it('moves status map and replacement help text into tooltips', () => {
    const root = mountForm(
      createForm({
        ...baseValues,
        status_map: [{ state: 'open', label: 'bug', status: 'Open' }],
        redaction_enabled: true,
        redaction_mode: 'terms',
        redaction_rules: [{ pattern: 'ticket-\\d+', replacement: '#', enabled: true }]
      })
    )

    expect(
      root.querySelector('[aria-label="admin.integrations.statusMap"]')
    ).not.toBeNull()
    const replacementTrigger = root.querySelector(
      '[aria-label="admin.integrations.redaction.rules.replacement"]'
    )
    expect(replacementTrigger).not.toBeNull()
    expect(replacementTrigger.closest('.hidden')).toBeNull()
    const tooltipText = [...root.querySelectorAll('[data-testid="tooltip-content"]')].map(
      (element) => element.textContent
    )
    expect(tooltipText.some((text) => text.includes('admin.integrations.statusMap.hint'))).toBe(
      true
    )
    expect(
      tooltipText.some((text) =>
        text.includes('admin.integrations.redaction.rules.replacement.description')
      )
    ).toBe(true)
  })

  it('orders direction before interval and puts the inbound block before shared switches', () => {
    const root = mountForm(createForm({ ...baseValues }), { provider: 'scion' })

    const labels = [...root.querySelectorAll('label')]
    const directionLabel = labels.find((element) =>
      element.textContent.includes('admin.integrations.direction.label')
    )
    const intervalLabel = labels.find((element) =>
      element.textContent.includes('admin.integrations.syncInterval')
    )
    expect(
      directionLabel.compareDocumentPosition(intervalLabel) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()

    const inboundBlock = root.querySelector('#inboundBlock')
    expect(inboundBlock.classList.contains('ml-4')).toBe(true)
    expect(inboundBlock.classList.contains('bg-muted')).toBe(true)
    expect(root.textContent).toContain('admin.integrations.inbound.group.import')
    expect(root.textContent).toContain('admin.integrations.inbound.group.behavior')
    expect(root.textContent).toContain('admin.integrations.inbound.group.scope')
    expect(inboundBlock.textContent).toContain('admin.integrations.sync.repositories')

    const syncComments = root.querySelector(
      '[aria-label="admin.integrations.inbound.syncComments"]'
    )
    expect(
      inboundBlock.compareDocumentPosition(syncComments) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  it('puts the outbound block before shared switches', () => {
    const root = mountForm(
      createForm({
        ...baseValues,
        sync_direction: 'outbound',
        outbound_rules: []
      }),
      { provider: 'scion' }
    )

    const outboundBlock = root.querySelector('#outboundBlock')
    expect(outboundBlock.classList.contains('ml-4')).toBe(true)
    expect(outboundBlock.classList.contains('bg-muted')).toBe(true)
    const syncComments = root.querySelector(
      '[aria-label="admin.integrations.inbound.syncComments"]'
    )
    expect(
      outboundBlock.compareDocumentPosition(syncComments) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  it('adds and removes status map rows through the form', () => {
    const form = createForm({
      ...baseValues,
      status_map: [{ state: 'open', label: 'bug', status: 'Open' }]
    })
    const root = mountForm(form, { provider: 'scion' })

    const addButton = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('admin.integrations.statusMap.add')
    )
    addButton.click()
    expect(form.setFieldValue).toHaveBeenCalledWith('status_map', [
      { state: 'open', label: 'bug', status: 'Open' },
      { state: '', label: '', status: '' }
    ])

    form.setFieldValue.mockClear()
    const removeButton = [...root.querySelectorAll('button')].find((button) =>
      button.textContent.includes('admin.integrations.statusMap.remove')
    )
    removeButton.click()
    expect(form.setFieldValue).toHaveBeenCalledWith('status_map', [])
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

  it('renders outbound rule targets as free text without the shared scope', async () => {
    const root = mountForm(createForm({
      sync_direction: 'outbound',
      outbound_rules: [{ trigger: { tags: [], statuses: [], priorities: [] }, target: 'group/project', labels: [], sla_warn_mode: 'fixed', sla_warn_before: '30m' }],
      redaction_enabled: false,
      close_on_close: false,
      sla_warn_mode: 'fixed'
    }))

    expect(root.querySelectorAll('[data-testid="outbound-rule"]')).toHaveLength(1)
    expect(root.textContent).not.toContain('admin.integrations.sync.projects')
    root.querySelector('[data-testid="toggle-outbound-rule"]').click()
    await settle()
    expect(root.querySelector('input[placeholder="group/project"]')).not.toBeNull()
  })

  it('uses the GitHub repository placeholder for the outbound target', async () => {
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

    root.querySelector('[data-testid="toggle-outbound-rule"]').click()
    await settle()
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

  it('renders one collapsed card per outbound rule and expands on toggle', async () => {
    const root = mountForm(createForm(outboundValues))
    const cards = [...root.querySelectorAll('[data-testid="outbound-rule"]')]
    expect(cards).toHaveLength(2)
    expect(root.textContent).toContain('规则 1')
    expect(root.textContent).toContain('规则 2')
    expect(root.querySelectorAll('[data-testid="toggle-outbound-rule"]')).toHaveLength(2)
    expect(
      [...root.querySelectorAll('[data-testid="toggle-outbound-rule"]')].every(
        (button) => button.getAttribute('aria-expanded') === 'false'
      )
    ).toBe(true)
    expect(root.textContent).not.toContain('admin.integrations.outbound.trigger.tags')
    expect(root.textContent).not.toContain('admin.integrations.outbound.target')
    expect(root.textContent).not.toContain('触发条件')
    expect(root.textContent).not.toContain('执行动作')
    expect(root.textContent).not.toContain('SLA 提醒时间来源')
    expect(root.textContent).not.toContain('SLA 提前提醒')

    const firstToggle = root.querySelector('[data-testid="toggle-outbound-rule"]')
    firstToggle.click()
    await settle()

    expect(firstToggle.getAttribute('aria-expanded')).toBe('true')
    expect(root.textContent).toContain('admin.integrations.outbound.trigger.tags')
    expect(root.textContent).toContain('admin.integrations.outbound.target')
    expect(root.textContent).toContain('触发条件')
    expect(root.textContent).toContain('执行动作')
    expect(root.textContent).toContain('SLA 提醒时间来源')
    expect(root.textContent).toContain('SLA 提前提醒')
    expect(root.querySelectorAll('[data-testid="outbound-rule"]')[0].textContent).toContain(
      'admin.integrations.outbound.trigger.tags'
    )
    expect(root.querySelectorAll('[data-testid="outbound-rule"]')[1].textContent).not.toContain(
      'admin.integrations.outbound.trigger.tags'
    )

    firstToggle.click()
    await settle()
    expect(firstToggle.getAttribute('aria-expanded')).toBe('false')
    expect(root.textContent).not.toContain('admin.integrations.outbound.trigger.tags')
  })

  it('keeps newly added outbound rules collapsed by default', async () => {
    const form = createForm({
      ...outboundValues,
      outbound_rules: outboundValues.outbound_rules.map((rule) => ({ ...rule }))
    })
    form.setFieldValue.mockImplementation((name, value) => {
      if (name === 'outbound_rules') form.values.outbound_rules = value
    })
    const root = mountForm(form)

    root.querySelector('[data-testid="add-outbound-rule"]').click()
    await settle()

    const cards = [...root.querySelectorAll('[data-testid="outbound-rule"]')]
    expect(cards).toHaveLength(3)
    expect(
      cards.every((card) =>
        card
          .querySelector('[data-testid="toggle-outbound-rule"]')
          .getAttribute('aria-expanded') === 'false'
      )
    ).toBe(true)
    expect(root.textContent).not.toContain('admin.integrations.outbound.trigger.tags')
  })

  it('expands rules that receive validation errors', async () => {
    const form = reactive({
      values: outboundValues,
      errors: {},
      setFieldValue: vi.fn()
    })
    const root = mountForm(form)

    expect(
      root.querySelectorAll('[data-testid="toggle-outbound-rule"]')[0].getAttribute('aria-expanded')
    ).toBe('false')

    form.errors = { 'outbound_rules[1].target': 'target required' }
    await settle()

    const toggles = [...root.querySelectorAll('[data-testid="toggle-outbound-rule"]')]
    expect(toggles[0].getAttribute('aria-expanded')).toBe('false')
    expect(toggles[1].getAttribute('aria-expanded')).toBe('true')
    expect(
      root.querySelectorAll('[data-testid="outbound-rule"]')[1].textContent
    ).toContain('admin.integrations.outbound.target')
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
    const firstRule = root.querySelector('[data-testid="redaction-rule"]')
    expect(firstRule.querySelector('label').classList.contains('md:sr-only')).toBe(true)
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
    summary_prompt: '',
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

    const digestPanel = root.querySelector('[data-testid="scion-digest-config"]')
    expect(digestPanel).not.toBeNull()
    expect(digestPanel.classList.contains('bg-muted')).toBe(true)
    expect(root.textContent).toContain('admin.integrations.scion.digest.title')
    expect(root.textContent).toContain('admin.integrations.scion.digest.anyTrigger')
    expect(root.textContent).toContain('admin.integrations.scion.digest.triggers')
    const autoSection = root.querySelector('[data-testid="digest-section-auto"]')
    expect(autoSection.getAttribute('role')).toBe('group')
    expect(autoSection.getAttribute('aria-label')).toContain(
      'admin.integrations.scion.digest.section.auto'
    )
    const eventsSection = root.querySelector('[data-testid="digest-section-events"]')
    expect(eventsSection.getAttribute('role')).toBe('group')
    expect(eventsSection.getAttribute('aria-label')).toContain(
      'admin.integrations.scion.digest.section.events'
    )
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.currentSummary')
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.summaryAction')
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.summary.rule')
    expect(root.querySelector('[data-testid="digest-section-content"]')).not.toBeNull()
    expect(root.textContent).toContain('admin.integrations.scion.digest.section.content')
    expect(root.textContent).toContain('admin.integrations.scion.digest.zeroHint')
    const rulesTrigger = root.querySelector(
      '[aria-label="admin.integrations.scion.digest.rulesInfo"]'
    )
    expect(rulesTrigger).not.toBeNull()
    const tooltipText = [...root.querySelectorAll('[data-testid="tooltip-content"]')].map(
      (element) => element.textContent
    )
    expect(
      tooltipText.some((text) =>
        text.includes('admin.integrations.scion.digest.anyTrigger.priority')
      )
    ).toBe(true)
    expect(
      tooltipText.some((text) =>
        text.includes('admin.integrations.scion.digest.anyTrigger.syncNote')
      )
    ).toBe(true)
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
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.summaryPrompt')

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
    expect(root.textContent).toContain('admin.integrations.scion.digest.summaryPrompt')
    expect(root.textContent).toContain('Summary provider')

    form.values.digest.summary_mode = 'template'
    await settle()
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.aiProvider')
    expect(root.textContent).not.toContain('admin.integrations.scion.digest.summaryPrompt')
  })
})
