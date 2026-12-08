<template>
  <ConversationPlaceholder v-if="route.name === 'livechat'" />
  <router-view v-else />
</template>

<script setup>
import { onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useIntervalFn, useDocumentVisibility } from '@vueuse/core'
import { useConversationStore } from '@main/stores/conversation'
import { CONVERSATION_LIST_TYPE } from '@main/constants/conversation'
import ConversationPlaceholder from '@/features/conversation/ConversationPlaceholder.vue'

const route = useRoute()
const conversationStore = useConversationStore()

const isLivechatList = () =>
  conversationStore.conversations.listType === CONVERSATION_LIST_TYPE.LIVECHAT

const fetchLivechat = () => {
  const hasStaleStatus =
    conversationStore.conversations.status !== '' ||
    conversationStore.conversations.listFilters.some(f => f.model === 'conversation_statuses')
  conversationStore.setListStatus('', false)
  if (hasStaleStatus) {
    conversationStore.resetConversations()
    conversationStore.fetchConversationsList(true, CONVERSATION_LIST_TYPE.LIVECHAT, 0, [])
    return
  }
  if (isLivechatList() && conversationStore.conversations.data.length > 0) {
    conversationStore.refreshConversationList()
    return
  }
  if (!isLivechatList()) conversationStore.resetConversations()
  conversationStore.fetchConversationsList(true, CONVERSATION_LIST_TYPE.LIVECHAT, 0, [])
}

onMounted(fetchLivechat)

const visibility = useDocumentVisibility()
const { pause, resume } = useIntervalFn(() => conversationStore.refreshConversationList(), 120000)
watch(visibility, (value) => {
  if (value === 'visible') {
    conversationStore.refreshConversationList()
    resume()
  } else {
    pause()
  }
})
</script>
