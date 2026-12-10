import { useRouter } from 'vue-router'
import { Contact, MessageSquare, MessageSquareText } from 'lucide-vue-next'
import { useUserStore } from '@main/stores/user'
import { permissions as perms } from '@main/constants/permissions'
import api from '@main/api'
import { SECTIONS } from '../sections'

export const ENTITY_SEARCH_MIN_LENGTH = 3

const RESULT_LIMIT = 10

const contactLabel = (contact) =>
  [contact.first_name, contact.last_name].filter(Boolean).join(' ') || contact.email

const MESSAGE_LABEL_MAX = 120

export const messageLabel = (message) => {
  const text = (message.snippet || message.text_content || '').replace(/\s+/g, ' ').trim()
  if (text) return text.length > MESSAGE_LABEL_MAX ? `${text.slice(0, MESSAGE_LABEL_MAX)}…` : text
  return message.conversation_subject || `#${message.conversation_reference_number}`
}

export const conversationHint = (message) =>
  [`#${message.conversation_reference_number}`, message.conversation_subject]
    .filter(Boolean)
    .join(' · ')

// A conversation already listed above does not need its matching messages listed again.
export const uniqueMessageResults = (conversations, messages) => {
  const listed = new Set(conversations.map((command) => command.conversationUUID))
  return messages.filter((command) => !listed.has(command.conversationUUID))
}

const settled = (result) => (result.status === 'fulfilled' ? result.value : [])

// Root-level searches that turn typed text into matching records, alongside the static commands.
export function useEntitySearch() {
  const router = useRouter()
  const userStore = useUserStore()

  const searchContacts = async (term) => {
    if (!userStore.can(perms.CONTACTS_READ_ALL)) return []
    const response = await api.searchContacts({ query: term, limit: RESULT_LIMIT })
    return (response.data.data || []).map((contact) => ({
      id: `search.contact.${contact.id}`,
      label: contactLabel(contact),
      hint: contact.email,
      section: SECTIONS.CONTACT_RESULTS,
      icon: Contact,
      run: () => router.push({ name: 'contact-detail', params: { id: contact.id } })
    }))
  }

  const searchConversations = async (term) => {
    if (!userStore.can(perms.CONVERSATIONS_READ)) return []
    const response = await api.searchConversations({ query: term, page_size: RESULT_LIMIT })
    return (response.data.data?.results || []).map((conversation) => ({
      id: `search.conversation.${conversation.uuid}`,
      conversationUUID: conversation.uuid,
      label: conversation.subject || `#${conversation.reference_number}`,
      hint: `#${conversation.reference_number} · ${conversation.status}`,
      section: SECTIONS.CONVERSATION_RESULTS,
      icon: MessageSquare,
      run: () =>
        router.push({
          name: 'inbox-conversation',
          params: { type: 'assigned', uuid: conversation.uuid }
        })
    }))
  }

  const searchMessages = async (term) => {
    if (!userStore.can(perms.MESSAGES_READ)) return []
    const response = await api.searchMessages({ query: term, page_size: RESULT_LIMIT })
    return (response.data.data?.results || []).map((message) => ({
      id: `search.message.${message.uuid}`,
      conversationUUID: message.conversation_uuid,
      label: messageLabel(message),
      hint: conversationHint(message),
      section: SECTIONS.MESSAGE_RESULTS,
      icon: MessageSquareText,
      run: () =>
        router.push({
          name: 'inbox-conversation',
          params: { type: 'assigned', uuid: message.conversation_uuid }
        })
    }))
  }

  const search = async (term) => {
    const [contacts, conversations, messages] = await Promise.allSettled([
      searchContacts(term),
      searchConversations(term),
      searchMessages(term)
    ])
    const conversationResults = settled(conversations)
    return [
      ...settled(contacts),
      ...conversationResults,
      ...uniqueMessageResults(conversationResults, settled(messages))
    ]
  }

  return { search }
}
