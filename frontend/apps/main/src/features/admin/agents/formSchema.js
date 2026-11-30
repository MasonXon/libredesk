import * as z from 'zod'
import { nameSchema } from '@shared-ui/utils/name.js'

export const createFormSchema = (t) => z.object({
  first_name: nameSchema(t, {
    min: 2,
    max: 50,
    message: t('validation.minmaxName', {
      min: 2,
      max: 50,
    }),
  }),

  last_name: z.string().optional(),

  email: z
    .string({
      required_error: t('globals.messages.required'),
    })
    .email({
      message: t('validation.invalidEmail'),
    }),

  send_welcome_email: z.boolean().optional(),

  teams: z.array(z.string()).default([]),

  roles: z.array(z.string()).min(1, t('validation.selectAtLeastOneRole')),

  new_password: z
    .string()
    .min(10, {
      message: t('globals.messages.strongPassword', { min: 10, max: 72 })
    })
    .max(72, {
      message: t('globals.messages.strongPassword', { min: 10, max: 72 })
    })
    .refine(val => /[a-z]/.test(val), t('globals.messages.strongPassword', { min: 10, max: 72 }))
    .refine(val => /[A-Z]/.test(val), t('globals.messages.strongPassword', { min: 10, max: 72 }))
    .refine(val => /\d/.test(val), t('globals.messages.strongPassword', { min: 10, max: 72 }))
    .refine(val => /[\W_]/.test(val), t('globals.messages.strongPassword', { min: 10, max: 72 }))
    .optional(),
  enabled: z.boolean().optional().default(true),
  availability_status: z.string().optional().default('offline'),
})
