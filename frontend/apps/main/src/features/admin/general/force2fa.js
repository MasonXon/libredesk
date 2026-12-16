import * as z from 'zod'

const DEFAULT_GRACE_HOURS = 48

export const deriveForce2FAState = (initialValues = {}) => {
  const enabled = Boolean(
    initialValues.force_2fa_admins ||
      initialValues.force_2fa_agents ||
      initialValues.force_2fa_all
  )
  const scope = initialValues.force_2fa_all
    ? 'all'
    : initialValues.force_2fa_agents
      ? 'agents'
      : 'admins'
  const graceHours = initialValues.force_2fa_grace_hours

  return {
    enabled,
    scope,
    grace_hours:
      graceHours === undefined || graceHours === null || graceHours === ''
        ? DEFAULT_GRACE_HOURS
        : Number(graceHours)
  }
}

export const toForce2FAOverrides = ({ enabled, scope, grace_hours }) => ({
  'app.force_2fa_admins': enabled && scope === 'admins',
  'app.force_2fa_agents': enabled && scope === 'agents',
  'app.force_2fa_all': enabled && scope === 'all',
  'app.force_2fa_grace_hours': grace_hours
})

export const normalizeGraceHours = (value, fallback) => {
  if (value === null || value === undefined) return fallback
  if (typeof value === 'string' && value.trim() === '') return fallback

  const hours = Number(value)
  if (!Number.isInteger(hours) || hours < 0 || hours > 720) return fallback
  return hours
}

const createGraceHoursSchema = (t) =>
  z.preprocess(
    (value) => (typeof value === 'string' && value.trim() === '' ? undefined : value),
    z.coerce
      .number({ invalid_type_error: t('admin.general.force2FAGraceHours.invalid') })
      .int({ message: t('admin.general.force2FAGraceHours.invalid') })
      .min(0, { message: t('admin.general.force2FAGraceHours.invalid') })
      .max(720, { message: t('admin.general.force2FAGraceHours.invalid') })
  )

export const createForce2FASchema = (t) =>
  z.discriminatedUnion('enabled', [
    z.object({
      enabled: z.literal(false),
      scope: z.string().optional(),
      grace_hours: z.unknown().optional()
    }),
    z.object({
      enabled: z.literal(true),
      scope: z.enum(['admins', 'agents', 'all']),
      grace_hours: createGraceHoursSchema(t)
    })
  ])
