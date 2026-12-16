import { describe, expect, test } from 'vitest'
import {
  createForce2FASchema,
  deriveForce2FAState,
  normalizeGraceHours,
  toForce2FAOverrides
} from './force2fa'

const mockT = (key) => key

describe('deriveForce2FAState', () => {
  test('all switches off disables forced 2FA and defaults the next enable to admins', () => {
    expect(deriveForce2FAState({ force_2fa_grace_hours: 12 })).toEqual({
      enabled: false,
      scope: 'admins',
      grace_hours: 12
    })
  })

  test('admins switch infers the admins scope', () => {
    expect(
      deriveForce2FAState({
        force_2fa_admins: true,
        force_2fa_grace_hours: 0
      })
    ).toEqual({
      enabled: true,
      scope: 'admins',
      grace_hours: 0
    })
  })

  test('agents switch infers the agents scope', () => {
    expect(
      deriveForce2FAState({
        force_2fa_agents: true,
        force_2fa_grace_hours: 24
      })
    ).toEqual({
      enabled: true,
      scope: 'agents',
      grace_hours: 24
    })
  })

  test('all switch infers the all scope', () => {
    expect(
      deriveForce2FAState({
        force_2fa_all: true,
        force_2fa_grace_hours: 48
      })
    ).toEqual({
      enabled: true,
      scope: 'all',
      grace_hours: 48
    })
  })

  test('legacy combinations prefer all over agents over admins', () => {
    expect(
      deriveForce2FAState({
        force_2fa_admins: true,
        force_2fa_agents: true,
        force_2fa_all: true,
        force_2fa_grace_hours: 48
      }).scope
    ).toBe('all')
    expect(
      deriveForce2FAState({
        force_2fa_admins: true,
        force_2fa_agents: true,
        force_2fa_grace_hours: 48
      }).scope
    ).toBe('agents')
  })

  test('missing grace period falls back to the backend default', () => {
    expect(deriveForce2FAState({}).grace_hours).toBe(48)
  })
})

describe('toForce2FAOverrides', () => {
  test('disabled writes every switch as false', () => {
    const overrides = toForce2FAOverrides({
      enabled: false,
      scope: 'all',
      grace_hours: 24
    })

    expect(overrides).toEqual({
      'app.force_2fa_admins': false,
      'app.force_2fa_agents': false,
      'app.force_2fa_all': false,
      'app.force_2fa_grace_hours': 24
    })
  })

  test('admins scope writes only the admins switch', () => {
    expect(
      toForce2FAOverrides({ enabled: true, scope: 'admins', grace_hours: 0 })
    ).toEqual({
      'app.force_2fa_admins': true,
      'app.force_2fa_agents': false,
      'app.force_2fa_all': false,
      'app.force_2fa_grace_hours': 0
    })
  })

  test('agents scope writes only the agents switch', () => {
    expect(
      toForce2FAOverrides({ enabled: true, scope: 'agents', grace_hours: 12 })
    ).toEqual({
      'app.force_2fa_admins': false,
      'app.force_2fa_agents': true,
      'app.force_2fa_all': false,
      'app.force_2fa_grace_hours': 12
    })
  })

  test('all scope writes only the all switch', () => {
    expect(
      toForce2FAOverrides({ enabled: true, scope: 'all', grace_hours: 720 })
    ).toEqual({
      'app.force_2fa_admins': false,
      'app.force_2fa_agents': false,
      'app.force_2fa_all': true,
      'app.force_2fa_grace_hours': 720
    })
  })
})

describe('createForce2FASchema', () => {
  const schema = createForce2FASchema(mockT)
  const valid = { enabled: true, scope: 'admins', grace_hours: 24 }

  test('accepts the grace period boundaries', () => {
    expect(() => schema.parse({ ...valid, grace_hours: 0 })).not.toThrow()
    expect(() => schema.parse({ ...valid, grace_hours: 720 })).not.toThrow()
  })

  test('rejects grace periods outside 0 to 720', () => {
    expect(() => schema.parse({ ...valid, grace_hours: -1 })).toThrow()
    expect(() => schema.parse({ ...valid, grace_hours: 721 })).toThrow()
  })

  test('rejects an empty grace period when forced 2FA is enabled', () => {
    expect(() => schema.parse({ ...valid, grace_hours: '' })).toThrow()
  })

  test('requires a whole number of hours', () => {
    expect(() => schema.parse({ ...valid, grace_hours: 1.5 })).toThrow()
  })

  test('coerces numeric input strings', () => {
    expect(schema.parse({ ...valid, grace_hours: '24' }).grace_hours).toBe(24)
  })

  test('rejects an unknown scope', () => {
    expect(() => schema.parse({ ...valid, scope: 'everyone' })).toThrow()
  })

  test('skips scope and grace validation when forced 2FA is disabled', () => {
    expect(() =>
      schema.parse({ enabled: false, scope: 'everyone', grace_hours: 721 })
    ).not.toThrow()
    expect(schema.parse({ enabled: false }).enabled).toBe(false)
  })
})

describe('normalizeGraceHours', () => {
  test('returns valid whole numbers between 0 and 720', () => {
    expect(normalizeGraceHours(0, 48)).toBe(0)
    expect(normalizeGraceHours('24', 48)).toBe(24)
    expect(normalizeGraceHours(720, 48)).toBe(720)
  })

  test('falls back for empty, missing, non-integer, or out-of-range values', () => {
    expect(normalizeGraceHours('', 48)).toBe(48)
    expect(normalizeGraceHours('   ', 48)).toBe(48)
    expect(normalizeGraceHours(null, 48)).toBe(48)
    expect(normalizeGraceHours(undefined, 48)).toBe(48)
    expect(normalizeGraceHours(1.5, 48)).toBe(48)
    expect(normalizeGraceHours(-1, 48)).toBe(48)
    expect(normalizeGraceHours(721, 48)).toBe(48)
    expect(normalizeGraceHours('not-a-number', 48)).toBe(48)
  })
})
