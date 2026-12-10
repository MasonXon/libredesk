import { useStorage } from '@vueuse/core'

// New replies start as private notes when enabled. Off by default so a reply
// only goes to the customer after the agent explicitly picks that mode.
const privateNoteByDefault = useStorage('reply-private-note-default', false)

export const useReplyPreferences = () => ({
  privateNoteByDefault,
  setPrivateNoteByDefault: (value) => {
    privateNoteByDefault.value = !!value
  }
})
