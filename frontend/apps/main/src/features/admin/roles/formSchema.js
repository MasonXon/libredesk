import * as z from 'zod'
import { nameSchema } from '@shared-ui/utils/name.js'

export const createFormSchema = (t) => z.object({
  name: nameSchema(t, {
    min: 2,
    max: 50,
    message: t('validation.minmaxName', { min: 2, max: 50 })
  }),

  description: z
    .string({
      required_error: t('globals.messages.required'),
    })
    .min(2, {
      message: t('validation.minmax', { min: 2, max: 300 })
    })
    .max(300, {
      message: t('validation.minmax', { min: 2, max: 300 })
    }),
  permissions: z.array(z.string()).optional()
})
