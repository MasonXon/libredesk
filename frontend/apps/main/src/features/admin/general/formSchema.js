import * as z from 'zod'

export const createFormSchema = (t) => z.object({
  site_name: z
    .string({
      required_error: t('globals.messages.required'),
    })
    .min(1, {
      message: t('admin.general.siteName.min'),
    }),
  brand_name: z.string().optional(),
  email_footer: z.string().optional(),
  login_footer: z.string().optional(),
  lang: z.string().optional(),
  timezone: z.string().optional(),
  business_hours_id: z.string().optional(),
  logo_url: z.string().url({
    message: t('admin.general.logoURL.valid'),
  }).or(z.literal(''))
    .optional(),
  root_url: z
    .string({
      required_error: t('globals.messages.required')
    })
    .url({
      message: t('admin.general.rootURL.valid')
    }).url(),
  favicon_url: z
    .string()
    .url({
      message: t('admin.general.faviconURL.valid')
    })
    .or(z.literal(''))
    .optional(),
  max_file_upload_size: z
    .number({
      required_error: t('globals.messages.required')
    })
    .min(1, {
      message: t('admin.general.maxAllowedFileUploadSize.valid')
    })
    .max(500, {
      message: t('admin.general.maxAllowedFileUploadSize.valid')
    }),
  allowed_file_upload_extensions: z.array(z.string()).nullable().optional().default([]),
  show_conversation_subject: z.boolean().optional(),
  block_assign_away_reassigning: z.boolean().optional(),
  check_updates: z.boolean().optional(),
  force_2fa_admins: z.boolean().default(false),
  force_2fa_agents: z.boolean().default(false),
  force_2fa_all: z.boolean().default(false),
  force_2fa_grace_hours: z.coerce.number().int().min(0).max(720)
})
