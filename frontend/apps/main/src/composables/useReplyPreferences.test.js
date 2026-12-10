import { expect, it } from 'vitest'
import { useReplyPreferences } from './useReplyPreferences'

it('defaults to sending normal replies', () => {
  expect(useReplyPreferences().privateNoteByDefault.value).toBe(false)
})

it('toggles the private note default', () => {
  const { privateNoteByDefault, setPrivateNoteByDefault } = useReplyPreferences()

  setPrivateNoteByDefault(true)
  expect(privateNoteByDefault.value).toBe(true)

  setPrivateNoteByDefault(false)
  expect(privateNoteByDefault.value).toBe(false)
})
