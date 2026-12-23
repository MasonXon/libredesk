// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: {
    'en-US': {
      'globals.messages.cancel': 'Cancel',
      'globals.messages.save': 'Save',
      'globals.messages.savedSuccessfully': 'Changes saved'
    }
  }
})

const { getAvailableLanguages, updateSettings, fetchSettings, fetchPublicConfig, store, generalForm, forceForm, emitToast } =
  vi.hoisted(() => {
    const fetchSettings = vi.fn()
    const fetchPublicConfig = vi.fn()
    return {
      getAvailableLanguages: vi.fn(),
      updateSettings: vi.fn(),
      fetchSettings,
      fetchPublicConfig,
      store: { settings: {}, fetchSettings, fetchPublicConfig },
      generalForm: { props: null, exposed: null },
      forceForm: { props: null, exposed: null },
      emitToast: vi.fn()
    }
  })

vi.mock('@/api', () => ({
  default: { getAvailableLanguages, updateSettings }
}))

vi.mock('@/stores/appSettings', () => ({
  useAppSettingsStore: () => store
}))

vi.mock('@/composables/useEmitter', () => ({
  useEmitter: () => ({ emit: emitToast })
}))

vi.mock('@/components/layout/LoadingOverlay.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots }) => () => h('div', slots.default?.())
    }
  }
})

vi.mock('@/features/admin/general/GeneralSettingForm.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: {
        initialValues: Object,
        availableLanguages: Array,
        submitForm: Function,
        hideActions: Boolean,
        showToast: Boolean
      },
      setup: (props, { expose }) => {
        generalForm.props = props
        generalForm.exposed = {
          submit: vi.fn().mockResolvedValue(true),
          reset: vi.fn(),
          validate: vi.fn().mockResolvedValue({ valid: true })
        }
        expose(generalForm.exposed)
        return () => h('div')
      }
    }
  }
})

vi.mock('@/features/admin/general/Force2FASettingForm.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: {
        initialValues: Object,
        submitForm: Function,
        hideActions: Boolean,
        showToast: Boolean
      },
      setup: (props, { expose }) => {
        forceForm.props = props
        forceForm.exposed = {
          submit: vi.fn().mockResolvedValue(true),
          reset: vi.fn(),
          validate: vi.fn().mockResolvedValue({ valid: true })
        }
        expose(forceForm.exposed)
        return () => h('div')
      }
    }
  }
})

import General from './General.vue'

const settings = {
  'app.site_name': 'Support',
  'app.brand_name': 'Support',
  'app.login_footer': '<p>Login</p>',
  'app.email_footer': '<p>Email</p>',
  'app.lang': 'en',
  'app.max_file_upload_size': 20,
  'app.favicon_url': 'https://support.example.com/favicon.ico',
  'app.logo_url': 'https://support.example.com/logo.png',
  'app.root_url': 'https://support.example.com',
  'app.allowed_file_upload_extensions': ['png', 'pdf'],
  'app.timezone': 'Asia/Shanghai',
  'app.business_hours_id': '1',
  'app.show_conversation_subject': true,
  'app.block_assign_away_reassigning': false,
  'app.check_updates': true,
  'app.force_2fa_admins': true,
  'app.force_2fa_agents': false,
  'app.force_2fa_all': false,
  'app.force_2fa_grace_hours': 24,
  'app.force_2fa_enforced_at': 1700000000,
  'app.version': '2.11.0',
  'app.update': { available: true },
  'app.restart_required': false
}

const REGULAR_GENERAL_KEYS = [
  'app.site_name',
  'app.brand_name',
  'app.login_footer',
  'app.email_footer',
  'app.lang',
  'app.max_file_upload_size',
  'app.favicon_url',
  'app.logo_url',
  'app.root_url',
  'app.allowed_file_upload_extensions',
  'app.timezone',
  'app.business_hours_id',
  'app.show_conversation_subject',
  'app.block_assign_away_reassigning',
  'app.check_updates'
]

let app

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mount = async () => {
  store.settings = structuredClone(settings)
  fetchSettings.mockImplementation(async () => store.settings)
  fetchPublicConfig.mockResolvedValue({})
  updateSettings.mockResolvedValue({})
  getAvailableLanguages.mockResolvedValue({ data: { data: [] } })

  app = createApp(General)
  app.use(i18n)
  const root = document.createElement('div')
  app.mount(root)
  await settle()
  await vi.waitFor(() =>
    expect(forceForm.props?.initialValues?.force_2fa_agents).toBe(false)
  )
  return root
}

beforeEach(() => {
  vi.clearAllMocks()
  store.settings = {}
  generalForm.props = null
  generalForm.exposed = null
  forceForm.props = null
  forceForm.exposed = null
})

afterEach(() => {
  app?.unmount()
  app = undefined
})

describe('Admin General settings', () => {
  it('renders one shared cancel/save action bar', async () => {
    const root = await mount()

    expect([...root.querySelectorAll('button')].map((button) => button.textContent.trim())).toEqual([
      'Cancel',
      'Save'
    ])
    expect(generalForm.props.hideActions).toBe(true)
    expect(forceForm.props.hideActions).toBe(true)
  })

  it('resets both forms from the shared cancel button', async () => {
    const root = await mount()

    root.querySelector('button').click()
    await nextTick()

    expect(generalForm.exposed.reset).toHaveBeenCalledOnce()
    expect(forceForm.exposed.reset).toHaveBeenCalledOnce()
  })

  it('validates and saves both forms from the shared save button', async () => {
    const root = await mount()

    root.querySelector('[data-testid="general-save"]').click()
    await vi.waitFor(() => expect(forceForm.exposed.submit).toHaveBeenCalled())

    expect(generalForm.exposed.validate).toHaveBeenCalledOnce()
    expect(forceForm.exposed.validate).toHaveBeenCalledOnce()
    expect(generalForm.exposed.submit).toHaveBeenCalledOnce()
    expect(emitToast).toHaveBeenCalledWith('show-toast', {
      description: 'Changes saved'
    })
  })

  it('does not save when either form is invalid', async () => {
    const root = await mount()
    generalForm.exposed.validate.mockResolvedValue({ valid: false })

    root.querySelector('[data-testid="general-save"]').click()
    await vi.waitFor(() => expect(generalForm.exposed.validate).toHaveBeenCalled())

    expect(generalForm.exposed.submit).not.toHaveBeenCalled()
    expect(forceForm.exposed.submit).not.toHaveBeenCalled()
    expect(emitToast).not.toHaveBeenCalled()
  })

  it('saves only regular General fields without any forced 2FA settings', async () => {
    await mount()
    const values = Object.fromEntries(
      REGULAR_GENERAL_KEYS.map((key) => [key.replace(/^app\./, ''), settings[key]])
    )

    await generalForm.props.submitForm(values)

    const body = updateSettings.mock.calls[0][1]
    expect(updateSettings).toHaveBeenCalledWith('general', body)
    expect(Object.keys(body).sort()).toEqual(REGULAR_GENERAL_KEYS.slice().sort())
    expect(Object.keys(body).every((key) => key.startsWith('app.'))).toBe(true)
    expect(Object.keys(body).some((key) => key.startsWith('force_2fa_'))).toBe(false)
    expect(body).not.toHaveProperty('app.force_2fa_grace_hours')
    expect(body).not.toHaveProperty('app.force_2fa_enforced_at')
    expect(fetchSettings).toHaveBeenCalledTimes(2)
    expect(fetchPublicConfig).toHaveBeenCalledTimes(1)
  })

  it('saves all regular General fields with exactly one forced 2FA scope', async () => {
    await mount()

    await forceForm.props.submitForm({ enabled: true, scope: 'agents', grace_hours: 24 })

    const body = updateSettings.mock.calls[0][1]
    const forceSwitches = [
      'app.force_2fa_admins',
      'app.force_2fa_agents',
      'app.force_2fa_all'
    ]

    expect(updateSettings).toHaveBeenCalledWith('general', body)
    for (const key of REGULAR_GENERAL_KEYS) {
      expect(body[key]).toEqual(settings[key])
    }
    expect(forceSwitches.filter((key) => body[key] === true)).toEqual([
      'app.force_2fa_agents'
    ])
    expect(body['app.force_2fa_grace_hours']).toBe(24)
    expect(body).not.toHaveProperty('app.force_2fa_enforced_at')
    expect(body).not.toHaveProperty('app.version')
    expect(body).not.toHaveProperty('app.update')
    expect(body).not.toHaveProperty('app.restart_required')
    expect(fetchSettings).toHaveBeenCalledTimes(2)
    expect(fetchPublicConfig).toHaveBeenCalledTimes(1)
  })
})
