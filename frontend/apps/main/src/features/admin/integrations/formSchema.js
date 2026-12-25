import * as z from 'zod'
import { isGoDuration } from '@shared-ui/utils/string.js'

const optionalURL = (message) => z.string().trim().url({ message }).or(z.literal('')).default('')

const requiredMessage = (t, labelKey) => t('globals.messages.required', { name: t(labelKey) })

const MAX_REDACTION_RULES = 50
const MAX_REDACTION_RULE_FIELD = 1024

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
  'redaction_rules',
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
  'outbound_rules',
  'labels',
  'sla_warn_mode',
  'sla_warn_before'
]

const PROVIDER_FIELDS = {
  gitlab: ['base_url', 'projects', 'outbound_project'],
  github: ['base_url', 'repositories', 'outbound_repository', 'tls_insecure', 'ca_cert'],
  scion: [
    'base_url',
    'repositories',
    'outbound_repository',
    'tls_insecure',
    'ca_cert',
    'sync_replies',
    'reply_mode',
    'digest'
  ]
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
const DEFAULT_RULE_SLA_WARN_MODE = 'fixed'
const DEFAULT_RULE_SLA_WARN_BEFORE = '30m'
const MAX_DIGEST_MINUTES = 10080
const MAX_DIGEST_COMMENTS = 200
const MAX_DIGEST_LABELS = 50
const MAX_DIGEST_TEMPLATE = 10000
const MAX_DIGEST_SUMMARY_PROMPT = 10000

export const DEFAULT_DIGEST = {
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

const slaWarnBeforeSchema = (t) =>
  z
    .string()
    .trim()
    .refine((value) => value === '' || (isGoDuration(value) && durationInSeconds(value) > 0), {
      message: t('validation.invalidDuration')
    })
    .default('')

const redactionRuleSchema = z.object({
  pattern: z.string().default(''),
  replacement: z.string().default(''),
  enabled: z.boolean().default(true)
})

const outboundRuleSchema = (t) =>
  z.object({
    id: z.string().default(''),
    trigger: z
      .object({
        tags: z.array(z.string()).default([]),
        statuses: z.array(z.string()).default([]),
        priorities: z.array(z.string()).default([])
      })
      .default(EMPTY_TRIGGER),
    target: z.string().trim().default(''),
    labels: z.array(z.string()).default([]),
    sla_warn_before: slaWarnBeforeSchema(t).default(DEFAULT_RULE_SLA_WARN_BEFORE),
    sla_warn_mode: z.enum(['fixed', 'auto']).default(DEFAULT_RULE_SLA_WARN_MODE)
  })

const digestSchema = (t) =>
  z.object({
    silence_minutes: z.coerce
      .number()
      .int()
      .min(0, { message: t('admin.integrations.scion.digest.numberRange') })
      .max(MAX_DIGEST_MINUTES, { message: t('admin.integrations.scion.digest.numberRange') })
      .default(DEFAULT_DIGEST.silence_minutes),
    max_wait_minutes: z.coerce
      .number()
      .int()
      .min(0, { message: t('admin.integrations.scion.digest.numberRange') })
      .max(MAX_DIGEST_MINUTES, { message: t('admin.integrations.scion.digest.numberRange') })
      .default(DEFAULT_DIGEST.max_wait_minutes),
    max_comments: z.coerce
      .number()
      .int()
      .min(0, { message: t('admin.integrations.scion.digest.numberRange') })
      .max(MAX_DIGEST_COMMENTS, { message: t('admin.integrations.scion.digest.numberRange') })
      .default(DEFAULT_DIGEST.max_comments),
    flush_on_close: z.boolean().default(DEFAULT_DIGEST.flush_on_close),
    flush_on_reopen: z.boolean().default(DEFAULT_DIGEST.flush_on_reopen),
    flush_labels: z.array(z.string()).default([]),
    summary_mode: z.enum(['template', 'ai']).default(DEFAULT_DIGEST.summary_mode),
    ai_provider_id: z.coerce.number().int().nonnegative().default(DEFAULT_DIGEST.ai_provider_id),
    summary_prompt: z
      .string()
      .refine((value) => [...value].length <= MAX_DIGEST_SUMMARY_PROMPT, {
        message: t('admin.integrations.scion.digest.invalid')
      })
      .default(DEFAULT_DIGEST.summary_prompt),
    template: z
      .string()
      .refine((value) => [...value].length <= MAX_DIGEST_TEMPLATE, {
        message: t('admin.integrations.scion.digest.invalid')
      })
      .default(DEFAULT_DIGEST.template)
  })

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
      reply_mode: z.enum(['immediate', 'manual', 'digest']).default('immediate'),
      digest: digestSchema(t).default(DEFAULT_DIGEST),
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
      redaction_rules: z.array(redactionRuleSchema).nullable().default(null),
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
      outbound_rules: z.array(outboundRuleSchema(t)).default([]),
      outbound_project: z.string().trim().default(''),
      outbound_repository: z.string().trim().default(''),
      repositories: z.array(z.string()).default([]),
      tls_insecure: z.boolean().default(false),
      ca_cert: z.string().default(''),
      baseline_on_first_run: z.boolean().default(true),
      sync_comments: z.boolean().default(true),
      sync_replies: z.boolean().default(false),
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

      validateRedactionRules(values.redaction_rules, ctx, t)

      if (provider === 'scion' && values.reply_mode === 'digest') {
        validateScionDigest(values.digest, ctx, t)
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
              : provider === 'scion'
                ? 'admin.integrations.scion.token'
                : 'admin.integrations.github.token'
          )
        })
      }

      if (provider === 'scion' && !values.base_url) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['base_url'],
          message: requiredMessage(t, 'admin.integrations.scion.baseURL')
        })
      }

      if (provider === 'gitlab') {
        if (values.sync_direction === 'inbound' && values.projects.length === 0) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['projects'],
            message: requiredMessage(t, 'admin.integrations.sync.projects')
          })
        }
      validateOutboundRules(values, 'gitlab', ctx, t)
        return
      }

      if (values.sync_direction === 'inbound' && values.repositories.length === 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['repositories'],
          message: requiredMessage(t, 'admin.integrations.sync.repositories')
        })
      }
      validateOutboundRules(values, 'github', ctx, t)
    })
}

const compileRedactionPattern = (pattern) => {
  let source = pattern
  let flags = ''
  let match
  while ((match = /^\(\?([ims]+)\)/.exec(source))) {
    for (const flag of match[1]) {
      if (!flags.includes(flag)) flags += flag
    }
    source = source.slice(match[0].length)
  }
  return new RegExp(source, flags)
}

const validateRedactionRules = (rules, ctx, t) => {
  if (rules === null || rules === undefined) return

  if (rules.length > MAX_REDACTION_RULES) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: ['redaction_rules'],
      message: t('admin.integrations.redaction.rules.tooMany', {
        max: MAX_REDACTION_RULES
      })
    })
  }

  const seen = new Set()
  for (const [index, rule] of rules.entries()) {
    const number = index + 1
    const pattern = rule.pattern.trim()
    if (!pattern) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['redaction_rules', index, 'pattern'],
        message: t('admin.integrations.redaction.rules.patternRequired', { number })
      })
    } else if (pattern.length > MAX_REDACTION_RULE_FIELD) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['redaction_rules', index, 'pattern'],
        message: t('admin.integrations.redaction.rules.patternTooLong', {
          number,
          max: MAX_REDACTION_RULE_FIELD
        })
      })
    } else {
      try {
        compileRedactionPattern(pattern)
      } catch {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['redaction_rules', index, 'pattern'],
          message: t('admin.integrations.redaction.rules.invalidPattern', { number })
        })
      }
    }

    if (rule.replacement.length > MAX_REDACTION_RULE_FIELD) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['redaction_rules', index, 'replacement'],
        message: t('admin.integrations.redaction.rules.replacementTooLong', {
          number,
          max: MAX_REDACTION_RULE_FIELD
        })
      })
    }

    const key = `${pattern}\u0000${rule.replacement}`
    if (seen.has(key)) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['redaction_rules', index, 'pattern'],
        message: t('admin.integrations.redaction.rules.duplicate', { number })
      })
    } else {
      seen.add(key)
    }
  }
}

const validateScionDigest = (digest, ctx, t) => {
  if (!digest) return

  const labels = digest.flush_labels.map((label) => label.trim())
  if (labels.some((label) => label === '') || new Set(labels).size > MAX_DIGEST_LABELS) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: ['digest', 'flush_labels'],
      message: t('admin.integrations.scion.digest.invalid')
    })
  }

  const hasTrigger =
    digest.silence_minutes > 0 ||
    digest.max_wait_minutes > 0 ||
    digest.max_comments > 0 ||
    digest.flush_on_close ||
    digest.flush_on_reopen ||
    labels.some(Boolean)
  if (!hasTrigger) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: ['digest'],
      message: t('admin.integrations.scion.digest.triggerRequired')
    })
  }

  if (digest.summary_mode === 'ai' && digest.ai_provider_id <= 0) {
    ctx.addIssue({
      code: z.ZodIssueCode.custom,
      path: ['digest', 'ai_provider_id'],
      message: t('admin.integrations.scion.digest.aiProvider.required')
    })
  }
}

const validateOutboundRules = (values, provider, ctx, t) => {
  if (values.sync_direction !== 'outbound') return

  const targetField = provider === 'gitlab' ? 'outbound_project' : 'outbound_repository'
  const rules = values.outbound_rules.length
    ? values.outbound_rules
    : legacyOutboundRules(values)
  if (rules.length === 0) return
  for (const [index, rule] of rules.entries()) {
    const trigger = rule.trigger || EMPTY_TRIGGER
    const hasTrigger = [trigger.tags, trigger.statuses, trigger.priorities].some(
      (dimension) => (dimension || []).length > 0
    )
    if (!hasTrigger) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: values.outbound_rules.length ? ['outbound_rules', index, 'trigger'] : ['trigger'],
        message: t('admin.integrations.outbound.rules.triggerRequired')
      })
    }

    if (!rule.target) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: values.outbound_rules.length ? ['outbound_rules', index, 'target'] : [targetField],
        message: t('admin.integrations.outbound.rules.targetRequired')
      })
    }
  }
}

const legacyOutboundRules = (values) => {
  const target = values.outbound_project || values.outbound_repository
  if (!target && !values.trigger?.tags?.length && !values.trigger?.statuses?.length && !values.trigger?.priorities?.length) {
    return []
  }
  return [
    {
      trigger: values.trigger,
      target,
      labels: values.labels,
      sla_warn_mode: values.sla_warn_mode,
      sla_warn_before: values.sla_warn_before
    }
  ]
}

export const buildIntegrationPayload = (values, provider) => {
  const payload = { provider }
  for (const field of [...SHARED_FIELDS, ...DIRECTION_FIELDS, ...PROVIDER_FIELDS[provider]]) {
    payload[field] = values[field] ?? (ARRAY_FIELDS.has(field) ? [] : null)
  }
  if (provider === 'scion' && payload.digest) {
    payload.digest = {
      ...payload.digest,
      flush_on_state_change: payload.digest.flush_on_reopen
    }
  }
  const submittedRules = values.outbound_rules || []
  payload.outbound_rules = submittedRules.map((rule) => ({
    id: rule.id || '',
    trigger: rule.trigger || EMPTY_TRIGGER,
    target: rule.target,
    labels: rule.labels || [],
    sla_warn_mode: rule.sla_warn_mode,
    sla_warn_before: rule.sla_warn_before
  }))
  if (submittedRules.length === 0) {
    const legacy = legacyOutboundRules(values)
    if (legacy.length > 0) {
      payload.outbound_rules = legacy.map((rule) => ({ id: '', ...rule }))
    }
  }
  const firstRule = payload.outbound_rules[0]
  if (firstRule) {
    payload.sla_warn_mode = firstRule.sla_warn_mode
    payload.sla_warn_before = firstRule.sla_warn_before
  }
  payload.inbound_enabled = values.sync_direction === 'inbound'
  payload.outbound_enabled = values.sync_direction === 'outbound'
  return payload
}
