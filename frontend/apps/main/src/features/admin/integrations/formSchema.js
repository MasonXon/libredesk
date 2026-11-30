import * as z from 'zod'
import { isGoDuration } from '@shared-ui/utils/string.js'

// Empty means "not configured", anything else must be a full http(s) URL.
const optionalURL = (message) =>
  z.string().trim().url({ message }).or(z.literal('')).optional()

export const createFormSchema = (t) => z.object({
  sync_interval: z
    .string()
    .trim()
    .refine(isGoDuration, t('validation.invalidDuration')),

  inbox_id: z.coerce.number().int().nonnegative().default(0),
  mail_customer: z.boolean().optional(),
  close_on_close: z.boolean().optional(),
  closed_status: z.string().trim().optional(),
  sla_warn_before: z
    .string()
    .trim()
    .refine((value) => value === '' || isGoDuration(value), t('validation.invalidDuration'))
    .optional(),

  gitlab_enabled: z.boolean().optional(),
  gitlab_base_url: optionalURL(t('validation.invalidUrl')),
  gitlab_token: z.string().optional(),
  gitlab_project: z.string().optional(),
  gitlab_labels: z.array(z.string()).nullable().optional().default([]),
  gitlab_trigger_tag: z.string().optional(),
  gitlab_webhook_secret: z.string().optional(),

  github_enabled: z.boolean().optional(),
  github_token: z.string().optional(),
  github_repositories: z.array(z.string()).nullable().optional().default([]),
  github_tls_insecure: z.boolean().optional(),
  github_ca_cert: z.string().optional(),
  github_baseline_on_first_run: z.boolean().optional(),
  github_sync_comments: z.boolean().optional(),
  github_tags: z.array(z.string()).nullable().optional().default([]),
  github_webhook_secret: z.string().optional(),

  redaction_enabled: z.boolean().optional(),
  redaction_terms: z.array(z.string()).nullable().optional().default([]),

  ai_redaction_enabled: z.boolean().optional(),
  ai_redaction_url: optionalURL(t('validation.invalidUrl')),
  ai_redaction_key: z.string().optional(),
  ai_redaction_model: z.string().optional()
})
