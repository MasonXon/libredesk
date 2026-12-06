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
  'redaction_mode',
  'redaction_terms',
  'redaction_prompt',
  'ai_redaction_provider_id',
  'api_token',
  'webhook_secret'
]

const DIRECTION_FIELDS = [
  'sync_direction',
  'mail_customer',
  'close_on_close',
  'closed_status',
  'baseline_on_first_run',
  'sync_comments',
  'tags',
  'inbound_labels',
  'opened_status',
  'status_map',
  'trigger',
  'labels',
  'sla_warn_mode',
  'sla_warn_before'
]

const PROVIDER_FIELDS = {
  gitlab: ['base_url', 'projects', 'outbound_project'],
  github: ['base_url', 'repositories', 'outbound_repository', 'tls_insecure', 'ca_cert']
}

const ARRAY_FIELDS = new Set([
  'redaction_terms',
  'labels',
  'projects',
  'repositories',
  'tags',
  'inbound_labels',
  'status_map'
])

const EMPTY_TRIGGER = { tags: [], statuses: [], priorities: [] }
const EMPTY_STATUS_MAP = []

export const createFormSchema = (t, { provider = 'gitlab', isNew = true, statuses = [] } = {}) => {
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
      sync_direction: z.enum(['inbound', 'outbound'], {
        required_error: requiredMessage(t, 'admin.integrations.direction.label'),
        invalid_type_error: requiredMessage(t, 'admin.integrations.direction.label')
      }),
      mail_customer: z.boolean().default(false),
      close_on_close: z.boolean().default(false),
      closed_status: z.string().trim().default(''),
      sla_warn_before: z
        .string()
        .trim()
        .refine((value) => value === '' || (isGoDuration(value) && durationInSeconds(value) > 0), {
          message: t('validation.invalidDuration')
        })
        .default(''),
      sla_warn_mode: z.enum(['fixed', 'auto']).default('fixed'),
      redaction_enabled: z.boolean().default(false),
      redaction_mode: z.enum(['terms', 'ai']).default('terms'),
      redaction_terms: z.array(z.string()).default([]),
      redaction_prompt: z.string().default(''),
      ai_redaction_provider_id: z.coerce.number().int().nonnegative().default(0),
      api_token: z.string().default(''),
      webhook_secret: z.string().default(''),
      base_url: optionalURL(t('validation.invalidUrl')),
      projects: z.array(z.string()).default([]),
      labels: z.array(z.string()).default([]),
      inbound_labels: z.array(z.string()).default([]),
      opened_status: z.string().trim().default(''),
      status_map: z
        .array(
          z.object({
            state: z.enum(['', 'open', 'closed']).default(''),
            label: z.string().trim().default(''),
            status: z.string().trim().default('')
          })
        )
        .default(EMPTY_STATUS_MAP),
      trigger_tag: z.string().trim().default(''),
      trigger: z
        .object({
          tags: z.array(z.string()).default([]),
          statuses: z.array(z.string()).default([]),
          priorities: z.array(z.string()).default([])
        })
        .default(EMPTY_TRIGGER),
      outbound_project: z.string().trim().default(''),
      outbound_repository: z.string().trim().default(''),
      repositories: z.array(z.string()).default([]),
      tls_insecure: z.boolean().default(false),
      ca_cert: z.string().default(''),
      baseline_on_first_run: z.boolean().default(true),
      sync_comments: z.boolean().default(true),
      tags: z.array(z.string()).default([])
    })
    .superRefine((values, ctx) => {
      if (
        values.redaction_enabled &&
        values.redaction_mode === 'ai' &&
        values.ai_redaction_provider_id <= 0
      ) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['ai_redaction_provider_id'],
          message: requiredMessage(t, 'admin.integrations.aiRedaction.provider')
        })
      }

      const knownStatuses = statuses.map((status) => status.name)
      if (
        values.sync_direction === 'inbound' &&
        values.opened_status &&
        knownStatuses.length > 0 &&
        !knownStatuses.some(
          (name) => name.toLowerCase() === values.opened_status.toLowerCase()
        )
      ) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['opened_status'],
          message: t('admin.integrations.inbound.openedStatus.invalid')
        })
      }

      if (values.enabled && values.sync_direction === 'inbound' && values.inbox_id <= 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['inbox_id'],
          message: requiredMessage(t, 'admin.integrations.inboxId')
        })
      }

      for (const [index, rule] of values.status_map.entries()) {
        if (!rule.status) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['status_map', index, 'status'],
            message: t('admin.integrations.statusMap.statusRequired')
          })
          continue
        }
        if (
          knownStatuses.length > 0 &&
          !knownStatuses.some((name) => name.toLowerCase() === rule.status.toLowerCase())
        ) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['status_map', index, 'status'],
            message: t('admin.integrations.statusMap.statusInvalid')
          })
        }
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
            message: requiredMessage(t, 'admin.integrations.sync.projects')
          })
        }
        validateOutboundTarget(values, 'outbound_project', values.projects, ctx, t)
        return
      }

      if (values.repositories.length === 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['repositories'],
          message: requiredMessage(t, 'admin.integrations.sync.repositories')
        })
      }
      validateOutboundTarget(values, 'outbound_repository', values.repositories, ctx, t)
    })
}

const validateOutboundTarget = (values, field, scope, ctx, t) => {
  if (values.sync_direction !== 'outbound') return

  const trigger = values.trigger || EMPTY_TRIGGER
  const hasTrigger = [trigger.tags, trigger.statuses, trigger.priorities].some(
    (dimension) => (dimension || []).length > 0
  )
  if (!hasTrigger) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: ['trigger'],
      message: t('admin.integrations.outbound.trigger.required')
    })
  }

  if (!values[field]) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: [field],
      message: t('admin.integrations.outbound.target.required')
    })
    return
  }
  if (!scope.includes(values[field])) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: [field],
      message: t('admin.integrations.outbound.target.invalid')
    })
  }
}

export const buildIntegrationPayload = (values, provider) => {
  const payload = { provider }
  for (const field of [...SHARED_FIELDS, ...DIRECTION_FIELDS, ...PROVIDER_FIELDS[provider]]) {
    payload[field] = values[field] ?? (ARRAY_FIELDS.has(field) ? [] : null)
  }
  payload.inbound_enabled = values.sync_direction === 'inbound'
  payload.outbound_enabled = values.sync_direction === 'outbound'
  return payload
}
