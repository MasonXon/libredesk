import * as z from 'zod'
import { isGoDuration } from '@shared-ui/utils/string.js'

const optionalURL = (message) => z.string().trim().url({ message }).or(z.literal('')).default('')

const requiredMessage = (t, labelKey) => t('globals.messages.required', { name: t(labelKey) })

const durationInSeconds = (value) => {
  const match = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(value)
  if (!match) return NaN
  const [, hours = '0', minutes = '0', seconds = '0'] = match
  return Number(hours) * 3600 + Number(minutes) * 60 + Number(seconds)
}

const SHARED_FIELDS = [
  'name',
  'enabled',
  'sync_interval',
  'inbox_id',
  'redaction_enabled',
  'redaction_terms',
  'ai_redaction_enabled',
  'ai_redaction_provider_id',
  'api_token',
  'webhook_secret'
]

const DIRECTION_FIELDS = [
  'inbound_enabled',
  'outbound_enabled',
  'mail_customer',
  'close_on_close',
  'closed_status',
  'baseline_on_first_run',
  'sync_comments',
  'tags',
  'trigger_tag',
  'labels',
  'sla_warn_mode',
  'sla_warn_before'
]

const PROVIDER_FIELDS = {
  gitlab: ['base_url', 'projects'],
  github: ['repositories', 'tls_insecure', 'ca_cert']
}

const ARRAY_FIELDS = new Set(['redaction_terms', 'labels', 'projects', 'repositories', 'tags'])

export const createFormSchema = (t, { provider = 'gitlab', isNew = true } = {}) => {
  const directionDefaults =
    provider === 'github'
      ? { inbound: true, outbound: false }
      : { inbound: false, outbound: true }

  return z
    .object({
      name: z
        .string()
        .trim()
        .min(1, { message: requiredMessage(t, 'globals.terms.name') }),
      enabled: z.boolean().default(false),
      sync_interval: z
        .string()
        .trim()
        .refine((value) => isGoDuration(value) && durationInSeconds(value) >= 10, {
          message: t('validation.invalidDuration')
        }),
      inbox_id: z.coerce.number().int().nonnegative().default(0),
      mail_customer: z.boolean().default(false),
      close_on_close: z.boolean().default(false),
      closed_status: z.string().trim().default(''),
      sla_warn_before: z
        .string()
        .trim()
        .refine((value) => value === '' || isGoDuration(value), {
          message: t('validation.invalidDuration')
        })
        .default(''),
      sla_warn_mode: z.enum(['fixed', 'auto']).default('fixed'),
      redaction_enabled: z.boolean().default(false),
      redaction_terms: z.array(z.string()).default([]),
      ai_redaction_enabled: z.boolean().default(false),
      ai_redaction_provider_id: z.coerce.number().int().nonnegative().default(0),
      api_token: z.string().default(''),
      webhook_secret: z.string().default(''),
      base_url: optionalURL(t('validation.invalidUrl')),
      projects: z.array(z.string()).default([]),
      labels: z.array(z.string()).default([]),
      trigger_tag: z.string().trim().default(''),
      repositories: z.array(z.string()).default([]),
      tls_insecure: z.boolean().default(false),
      ca_cert: z.string().default(''),
      baseline_on_first_run: z.boolean().default(true),
      sync_comments: z.boolean().default(true),
      tags: z.array(z.string()).default([]),
      inbound_enabled: z.boolean().default(directionDefaults.inbound),
      outbound_enabled: z.boolean().default(directionDefaults.outbound)
    })
    .superRefine((values, ctx) => {
      if (values.ai_redaction_enabled && values.ai_redaction_provider_id <= 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['ai_redaction_provider_id'],
          message: requiredMessage(t, 'admin.integrations.aiRedaction.provider')
        })
      }

      if (values.enabled && values.inbound_enabled && values.inbox_id <= 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['inbox_id'],
          message: requiredMessage(t, 'admin.integrations.inboxId')
        })
      }

      if (!values.enabled) return

      if (!values.api_token && isNew) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['api_token'],
          message: requiredMessage(
            t,
            provider === 'gitlab'
              ? 'admin.integrations.gitlab.token'
              : 'admin.integrations.github.token'
          )
        })
      }

      if (provider === 'gitlab') {
        if (values.projects.length === 0) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['projects'],
            message: requiredMessage(t, 'admin.integrations.gitlab.projects')
          })
        }
        return
      }

      if (values.repositories.length === 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['repositories'],
          message: requiredMessage(t, 'admin.integrations.github.repositories')
        })
      }
    })
}

export const buildIntegrationPayload = (values, provider) => {
  const payload = { provider }
  for (const field of [...SHARED_FIELDS, ...DIRECTION_FIELDS, ...PROVIDER_FIELDS[provider]]) {
    payload[field] = values[field] ?? (ARRAY_FIELDS.has(field) ? [] : null)
  }
  return payload
}
