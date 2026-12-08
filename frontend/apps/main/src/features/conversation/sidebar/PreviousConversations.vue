<template>
  <div
    v-if="
      !conversationStore.conversation?.loading &&
      conversationStore.current?.previous_conversations?.length === 0
    "
    class="text-center text-sm text-muted-foreground py-4"
  >
    {{ $t('conversation.sidebar.noPreviousConvo') }}
  </div>
  <div v-else class="grid gap-2.5">
    <router-link
      v-for="conversation in conversationStore.current?.previous_conversations || []"
      :key="conversation.uuid"
      :to="{
        name: $route.name,
        params: {
          ...$route.params,
          uuid: conversation.uuid
        }
      }"
      class="block min-w-0 text-[13px] font-semibold hover:text-primary"
      :class="{ 'text-primary': conversation.uuid === conversationStore.current?.uuid }"
      :aria-current="conversation.uuid === conversationStore.current?.uuid ? 'page' : undefined"
    >
      <Tooltip>
        <TooltipTrigger as-child>
          <span class="block truncate">{{ conversation.subject }}</span>
        </TooltipTrigger>
        <TooltipContent>{{ conversation.subject }}</TooltipContent>
      </Tooltip>
      <span class="mt-0.5 flex items-baseline justify-between gap-2">
        <span class="min-w-0 truncate font-mono text-xs font-normal text-muted-foreground">
          {{ conversation.last_message }}
        </span>
        <Tooltip v-if="conversation.created_at">
          <TooltipTrigger as-child>
            <span class="shrink-0 font-mono text-xs font-normal text-muted-foreground">
              {{ formatDate(new Date(conversation.created_at), locale) }}
            </span>
          </TooltipTrigger>
          <TooltipContent>
            <div class="space-y-1 text-xs">
              <p>
                {{ $t('globals.terms.createdAt') }}:
                {{ formatFullTimestamp(new Date(conversation.created_at), locale) }}
              </p>
              <p v-if="conversation.last_message_at">
                {{ $t('globals.terms.lastMessageAt') }}:
                {{ formatFullTimestamp(new Date(conversation.last_message_at), locale) }}
              </p>
            </div>
          </TooltipContent>
        </Tooltip>
      </span>
    </router-link>
  </div>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import { useConversationStore } from '@/stores/conversation'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { formatDate, formatFullTimestamp } from '@shared-ui/utils/datetime.js'

const conversationStore = useConversationStore()
const { locale } = useI18n()
</script>
