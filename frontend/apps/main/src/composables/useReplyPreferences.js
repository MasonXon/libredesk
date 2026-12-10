import { useStorage } from '@vueuse/core'

// New replies start as private notes when enabled. Off by default so a reply
// only goes to the customer after the agent explicitly picks that mode.
let privateNoteByDefault = null

const preference = () => {
  if (!privateNoteByDefault) {
    privateNoteByDefault = useStorage('reply-private-note-default', false)
  }
  return privateNoteByDefault
}

export const useReplyPreferences = () => ({
  privateNoteByDefault: preference(),
  setPrivateNoteByDefault: (value) => {
    preference().value = !!value
  }
})
