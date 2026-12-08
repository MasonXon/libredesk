<template>
  <div
    v-if="
      !conversationStore.conversation?.loading &&
      conversationStore.current?.previous_conversations?.length === 0
    "
    class="text-center text-[13px] text-muted-foreground py-4"
  >
    {{ $t('conversation.sidebar.noPreviousConvo') }}
  </div>
  <div v-else class="grid max-h-64 gap-2.5 overflow-y-auto overscroll-contain pr-1">
    <router-link
      v-for="conversation in filteredConversations"
      :key="conversation.uuid"
      :to="{
        name: $route.name,
        params: {
          ...$route.params,
          uuid: conversation.uuid
        }
      }"
      class="block min-w-0 truncate text-[13px] hover:text-primary"
      :class="{ 'text-primary': conversation.uuid === conversationStore.current?.uuid }"
      :aria-current="conversation.uuid === conversationStore.current?.uuid ? 'page' : undefined"
    >
      <Tooltip>
        <TooltipTrigger as-child>
          <span class="block truncate">{{ conversation.subject }}</span>
        </TooltipTrigger>
        <TooltipContent>{{ conversation.subject }}</TooltipContent>
      </Tooltip>
    </router-link>
    <p
      v-if="filteredConversations.length === 0"
      class="py-2 text-center text-[13px] text-muted-foreground"
    >
      {{ $t('globals.messages.noResultsFound') }}
    </p>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useConversationStore } from '@/stores/conversation'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'

const props = defineProps({
  searchTerm: {
    type: String,
    default: ''
  }
})

const conversationStore = useConversationStore()

const filteredConversations = computed(() => {
  const conversations = conversationStore.current?.previous_conversations || []
  const term = props.searchTerm.trim().toLowerCase()
  if (!term) return conversations
  return conversations.filter((conversation) =>
    `${conversation.subject || ''} ${conversation.last_message || ''}`.toLowerCase().includes(term)
  )
})
</script>
