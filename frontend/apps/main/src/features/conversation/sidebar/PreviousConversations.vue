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
  <div v-else>
    <div v-if="searchOpen" class="relative mb-2">
      <Search
        class="pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <Input
        ref="searchInput"
        v-model="searchTerm"
        :placeholder="$t('conversation.search')"
        class="h-8 pl-7 pr-7 text-[13px]"
        @keydown.esc="closeSearch"
      />
      <button
        type="button"
        class="absolute right-1.5 top-1/2 flex size-5 -translate-y-1/2 items-center justify-center rounded text-muted-foreground hover:text-foreground"
        :aria-label="$t('globals.messages.close')"
        @click="closeSearch"
      >
        <X class="size-3.5" aria-hidden="true" />
      </button>
    </div>
    <div class="no-scrollbar grid max-h-64 gap-2.5 overflow-y-auto overscroll-contain pr-1">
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
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { Search, X } from 'lucide-vue-next'
import { useConversationStore } from '@/stores/conversation'
import { Input } from '@shared-ui/components/ui/input'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'

const conversationStore = useConversationStore()

const searchOpen = ref(false)
const searchTerm = ref('')
const searchInput = ref(null)

const filteredConversations = computed(() => {
  const conversations = conversationStore.current?.previous_conversations || []
  const term = searchTerm.value.trim().toLowerCase()
  if (!term) return conversations
  return conversations.filter((conversation) =>
    `${conversation.subject || ''} ${conversation.last_message || ''}`.toLowerCase().includes(term)
  )
})

const openSearch = () => {
  searchOpen.value = true
  nextTick(() => searchInput.value?.$el?.focus())
}

const closeSearch = () => {
  searchOpen.value = false
  searchTerm.value = ''
}

defineExpose({ openSearch })
</script>
