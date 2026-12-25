// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'

const { api, emitter, routerPush, integrationForm, webhookDialog, formState, routeState } =
  vi.hoisted(() => ({
    api: {
      getAIProviders: vi.fn(),
      getStatuses: vi.fn(),
      getPriorities: vi.fn(),
      getDefaultRedactionRules: vi.fn(),
      getIntegration: vi.fn(),
      createIntegration: vi.fn(),
      updateIntegration: vi.fn()
    },
    emitter: { emit: vi.fn() },
    routerPush: vi.fn(),
    integrationForm: { props: null, emit: null },
    webhookDialog: { props: null, emit: null },
    formState: { submitValues: {}, setValuesCalls: [] },
    routeState: { provider: 'scion' }
  }))

vi.mock('@/api', () => ({ default: api }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ meta: { provider: routeState.provider } }),
  useRouter: () => ({ push: routerPush })
}))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key) => key })
}))
vi.mock('vee-validate', () => ({
  useForm: () => ({
    handleSubmit: (callback) => async () => callback(formState.submitValues),
    setFieldValue: vi.fn(),
    setValues: (values) => {
      formState.setValuesCalls.push(values)
      formState.submitValues = { ...formState.submitValues, ...values }
    }
  })
}))
vi.mock('@vee-validate/zod', () => ({
  toTypedSchema: (schema) => schema
}))
vi.mock('@/composables/useEmitter', () => ({
  useEmitter: () => emitter
}))
vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error?.message || 'error' })
}))
vi.mock('@/components/layout/LoadingOverlay.vue', () => ({
  default: {
    props: ['loading'],
    setup: (props, { slots }) =>
      () => h('div', { 'data-loading': String(props.loading) }, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/breadcrumb', () => ({
  CustomBreadcrumb: { setup: () => () => h('nav') }
}))
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: {
    setup: (_, { slots, attrs }) => () => h('button', attrs, slots.default?.())
  }
}))
vi.mock('@/features/admin/integrations/IntegrationForm.vue', () => ({
  default: {
    props: [
      'form',
      'provider',
      'isNewForm',
      'hasToken',
      'webhookUrl',
      'webhookSecret',
      'directionAmbiguous'
    ],
    emits: ['submit'],
    setup(props, { emit, slots }) {
      integrationForm.props = props
      integrationForm.emit = emit
      return () => h('form', { 'data-testid': 'integration-form' }, slots.footer?.())
    }
  }
}))
vi.mock('@/views/admin/integrations/WebhookSetupDialog.vue', () => ({
  default: {
    props: ['open', 'provider', 'webhookUrl', 'webhookSecret'],
    emits: ['done'],
    setup(props, { emit }) {
      webhookDialog.props = props
      webhookDialog.emit = emit
      return () =>
        h('div', { 'data-testid': 'webhook-setup-dialog', 'data-open': String(props.open) })
    }
  }
}))

import CreateEditIntegration from './CreateEditIntegration.vue'

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountView = async (props = {}) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    render: () => h(CreateEditIntegration, props)
  })
  app.mount(host)
  await settle()
}

const submit = async () => {
  await integrationForm.emit('submit', { preventDefault: () => {} })
  await settle()
}

beforeEach(() => {
  vi.resetAllMocks()
  integrationForm.props = null
  integrationForm.emit = null
  webhookDialog.props = null
  webhookDialog.emit = null
  routeState.provider = 'scion'
  formState.setValuesCalls = []
  formState.submitValues = {
    name: 'Scion',
    sync_direction: 'outbound',
    webhook_secret: '',
    outbound_rules: []
  }
  api.getAIProviders.mockResolvedValue({ data: { data: [] } })
  api.getStatuses.mockResolvedValue({ data: { data: [] } })
  api.getPriorities.mockResolvedValue({ data: { data: [] } })
  api.getDefaultRedactionRules.mockResolvedValue({ data: { data: [] } })
  api.updateIntegration.mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('CreateEditIntegration webhook setup', () => {
  it('shows the created webhook URL and secret for scion and returns to the list', async () => {
    api.createIntegration.mockResolvedValue({
      data: {
        data: {
          id: 9,
          webhook_url: 'https://desk.example.com/webhooks/integrations/scion/9',
          webhook_secret: 'c'.repeat(32)
        }
      }
    })
    await mountView()

    expect(webhookDialog.props.open).toBe(false)
    await submit()

    expect(api.createIntegration).toHaveBeenCalledTimes(1)
    expect(api.createIntegration.mock.calls[0][0]).toMatchObject({
      provider: 'scion',
      webhook_secret: ''
    })
    expect(webhookDialog.props.open).toBe(true)
    expect(webhookDialog.props.webhookUrl).toBe(
      'https://desk.example.com/webhooks/integrations/scion/9'
    )
    expect(webhookDialog.props.webhookSecret).toBe('c'.repeat(32))
    expect(routerPush).not.toHaveBeenCalled()

    webhookDialog.emit('done')
    await settle()

    expect(webhookDialog.props.open).toBe(false)
    expect(routerPush).toHaveBeenCalledTimes(1)
    expect(routerPush).toHaveBeenCalledWith({ name: 'scion-integration-list' })
  })

  it('returns to the list after creating an integration for another provider', async () => {
    routeState.provider = 'github'
    api.createIntegration.mockResolvedValue({
      data: {
        data: {
          id: 3,
          webhook_url: 'https://desk.example.com/webhooks/integrations/github/3',
          webhook_secret: 'e'.repeat(32)
        }
      }
    })
    await mountView()
    await submit()

    expect(webhookDialog.props.provider).toBe('github')
    expect(webhookDialog.props.webhookSecret).toBe('e'.repeat(32))

    webhookDialog.emit('done')
    await settle()

    expect(routerPush).toHaveBeenCalledWith({ name: 'github-integration-list' })
  })

  it('passes the loaded webhook URL and secret to the edit form', async () => {
    api.getIntegration.mockResolvedValue({
      data: {
        data: {
          id: 7,
          name: 'Scion',
          has_token: true,
          webhook_url: 'https://desk.example.com/webhooks/integrations/scion/7',
          webhook_secret: 'd'.repeat(48),
          direction_ambiguous: true,
          outbound_rules: [],
          digest: {}
        }
      }
    })
    await mountView({ id: '7' })

    expect(api.getIntegration).toHaveBeenCalledWith('7')
    expect(integrationForm.props.isNewForm).toBe(false)
    expect(integrationForm.props.hasToken).toBe(true)
    expect(integrationForm.props.webhookUrl).toBe(
      'https://desk.example.com/webhooks/integrations/scion/7'
    )
    expect(integrationForm.props.webhookSecret).toBe('d'.repeat(48))
    expect(integrationForm.props.directionAmbiguous).toBe(true)
    expect(webhookDialog.props.open).toBe(false)

    expect(formState.setValuesCalls[0].webhook_secret).toBe('d'.repeat(48))
    expect(formState.setValuesCalls[0].digest.summary_prompt).toBe('')

    await submit()

    expect(api.updateIntegration).toHaveBeenCalledTimes(1)
    expect(api.updateIntegration.mock.calls[0][0]).toBe('7')
    expect(api.updateIntegration.mock.calls[0][1]).toMatchObject({
      provider: 'scion',
      webhook_secret: 'd'.repeat(48)
    })
    expect(api.updateIntegration.mock.calls[0][1].digest.summary_prompt).toBe('')
    expect(api.createIntegration).not.toHaveBeenCalled()
  })

  it('preserves the AI summary prompt on edit and save', async () => {
    api.getIntegration.mockResolvedValue({
      data: {
        data: {
          id: 8,
          name: 'Scion',
          has_token: true,
          outbound_rules: [],
          digest: {
            summary_mode: 'ai',
            ai_provider_id: 9,
            summary_prompt: '自定义摘要提示词'
          }
        }
      }
    })
    await mountView({ id: '8' })

    expect(formState.setValuesCalls[0].digest.summary_prompt).toBe('自定义摘要提示词')

    await submit()

    expect(api.updateIntegration).toHaveBeenCalledTimes(1)
    expect(api.updateIntegration.mock.calls[0][1].digest).toMatchObject({
      summary_mode: 'ai',
      ai_provider_id: 9,
      summary_prompt: '自定义摘要提示词'
    })
  })
})
