import { describe, expect, test } from 'vitest'
import { buildGeneralPayload } from './generalPayload'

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
  'app.force_2fa_admins': false,
  'app.force_2fa_agents': true,
  'app.force_2fa_all': false,
  'app.force_2fa_grace_hours': 48,
  'app.force_2fa_enforced_at': 1700000000,
  'app.version': '2.11.0',
  'app.update': { available: true },
  'app.restart_required': false,
  'app.some_new_setting': 'kept'
}

describe('buildGeneralPayload', () => {
  test('picks every app setting including ones not previously whitelisted', () => {
    const payload = buildGeneralPayload(settings, {})

    for (const key of Object.keys(settings).filter((key) => key.startsWith('app.'))) {
      if (
        ['app.force_2fa_enforced_at', 'app.version', 'app.update', 'app.restart_required'].includes(
          key
        )
      ) {
        continue
      }
      expect(payload[key]).toEqual(settings[key])
    }
    expect(payload['app.some_new_setting']).toBe('kept')
  })

  test('excludes runtime and enforcement metadata', () => {
    const payload = buildGeneralPayload(settings, {})

    expect(payload).not.toHaveProperty('app.version')
    expect(payload).not.toHaveProperty('app.update')
    expect(payload).not.toHaveProperty('app.restart_required')
    expect(payload).not.toHaveProperty('app.force_2fa_enforced_at')
  })

  test('merges overrides after whitelisted settings', () => {
    const payload = buildGeneralPayload(settings, {
      'app.site_name': 'Overridden',
      'app.force_2fa_admins': true,
      'app.force_2fa_agents': false
    })

    expect(payload['app.site_name']).toBe('Overridden')
    expect(payload['app.force_2fa_admins']).toBe(true)
    expect(payload['app.force_2fa_agents']).toBe(false)
  })

  test('returns null for an empty snapshot', () => {
    expect(buildGeneralPayload({}, {})).toBeNull()
    expect(buildGeneralPayload(null, {})).toBeNull()
  })

  test('returns null when no General settings are present', () => {
    expect(
      buildGeneralPayload({ 'app.version': '2.11.0', 'app.update': {} }, {})
    ).toBeNull()
  })

  test('does not mutate the settings snapshot', () => {
    const snapshot = structuredClone(settings)

    buildGeneralPayload(settings, { 'app.site_name': 'Overridden' })

    expect(settings).toEqual(snapshot)
  })
})
