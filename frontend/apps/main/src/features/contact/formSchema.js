import * as z from 'zod'
import { phoneNumberSchema } from '@shared-ui/utils/phone.js'

export const createFormSchema = (t) => z.object({
    first_name: z
        .string({
            required_error: t('globals.messages.required'),
        })
        .min(1, {
            message: t('globals.messages.required'),
        })
        .max(50, {
            message: t('validation.minmax', {
                min: 1,
                max: 50,
            })
        }),
    enabled: z.boolean().optional(),
    last_name: z.string().optional(),
    phone_number: phoneNumberSchema(t).optional().nullable(),
    phone_number_country_code: z.string().optional().nullable(),
    country: z.string().optional().nullable(),
    company: z
        .string()
        .max(140, {
            message: t('globals.messages.maxLength', { max: 140 })
        })
        .optional()
        .nullable(),
    avatar_url: z.string().optional().nullable(),
    email: z
        .string()
        .email({
            message: t('validation.invalidEmail'),
        })
        .or(z.literal(''))
        .optional()
        .nullable(),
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
}).superRefine((data, ctx) => {
    if (!data.email && !data.phone_number) {
        ctx.addIssue({
            code: z.ZodIssueCode.custom,
            message: t('contact.emailOrPhoneRequired'),
            path: ['email']
        })
    }
})
