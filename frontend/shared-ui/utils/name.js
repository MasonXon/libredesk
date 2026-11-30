import { z } from 'zod'

// Scripts where a one character name is legitimate, e.g. 岳, 斉, 한.
const CJK_CHARACTER = /[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff\uac00-\ud7af]/

// Counts by code point so multi byte characters are not counted twice.
export const countCharacters = (value) => Array.from((value || '').trim()).length

export const isSingleCharacterName = (value) => {
  const trimmed = (value || '').trim()
  return countCharacters(trimmed) === 1 && CJK_CHARACTER.test(trimmed)
}

/**
 * Name field with a two character minimum, except for a single CJK character
 * which is a valid name on its own.
 */
export const nameSchema = (t, { min = 2, max, message } = {}) =>
  z
    .string({
      required_error: t('globals.messages.required'),
    })
    .refine(
      (value) => {
        const length = countCharacters(value)
        if (length === 0) return false
        if (max !== undefined && length > max) return false
        return length >= min || isSingleCharacterName(value)
      },
      { message }
    )
