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
  'mail_customer',
  'close_on_close',
  'closed_status',
  'sla_warn_before',
  'redaction_enabled',
  'redaction_terms',
  'ai_redaction_enabled',
  'ai_redaction_url',
  'ai_redaction_key',
  'ai_redaction_model',
  'api_token',
  'webhook_secret'
]

const PROVIDER_FIELDS = {
  gitlab: ['base_url', 'project', 'labels', 'trigger_tag'],
  github: [
    'repositories',
    'tls_insecure',
    'ca_cert',
    'baseline_on_first_run',
    'sync_comments',
    'tags'
  ]
}

const ARRAY_FIELDS = new Set(['redaction_terms', 'labels', 'repositories', 'tags'])

export const createFormSchema = (t, { provider = 'gitlab', isNew = true } = {}) =>
  z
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
      redaction_enabled: z.boolean().default(false),
      redaction_terms: z.array(z.string()).default([]),
      ai_redaction_enabled: z.boolean().default(false),
      ai_redaction_url: optionalURL(t('validation.invalidUrl')),
      ai_redaction_key: z.string().default(''),
      ai_redaction_model: z.string().trim().default(''),
      api_token: z.string().default(''),
      webhook_secret: z.string().default(''),
      base_url: optionalURL(t('validation.invalidUrl')),
      project: z.string().trim().default(''),
      labels: z.array(z.string()).default([]),
      trigger_tag: z.string().trim().default(''),
      repositories: z.array(z.string()).default([]),
      tls_insecure: z.boolean().default(false),
      ca_cert: z.string().default(''),
      baseline_on_first_run: z.boolean().default(false),
      sync_comments: z.boolean().default(false),
      tags: z.array(z.string()).default([])
    })
    .superRefine((values, ctx) => {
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
        if (!values.project) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['project'],
            message: requiredMessage(t, 'admin.integrations.gitlab.project')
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

export const buildIntegrationPayload = (values, provider) => {
  const payload = { provider }
  for (const field of [...SHARED_FIELDS, ...PROVIDER_FIELDS[provider]]) {
    payload[field] = values[field] ?? (ARRAY_FIELDS.has(field) ? [] : null)
  }
  return payload
}
