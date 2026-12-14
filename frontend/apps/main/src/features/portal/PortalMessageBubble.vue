<template>
  <article class="flex" :class="message.is_agent ? 'justify-start' : 'justify-end'">
    <div
      class="flex min-w-0 max-w-[min(80%,42rem)] flex-col"
      :class="message.is_agent ? 'items-start' : 'items-end'"
    >
      <div
        class="max-w-full min-w-0 rounded-lg px-3 py-2.5 text-[13px] leading-[1.6]"
        :class="
          message.is_agent
            ? 'border border-border bg-card text-ink'
            : 'bg-primary text-primary-foreground'
        "
      >
        <div v-if="!message.group_with_prev" class="mb-1 flex items-center gap-2 text-xs">
          <span class="font-medium">{{ message.author_name }}</span>
          <span :class="message.is_agent ? 'text-muted-foreground' : 'opacity-70'">
            {{ formatMessageTimestamp(message.created_at, locale) }}
          </span>
        </div>

        <div
          v-if="message.html"
          class="prose prose-sm max-w-none break-words"
          :class="message.is_agent ? 'text-ink' : 'prose-invert text-primary-foreground'"
          v-html="message.html"
        ></div>
        <p v-else class="whitespace-pre-wrap break-words">{{ message.text }}</p>

        <BubbleAttachmentPreview
          v-if="message.attachments?.length"
          class="mt-2"
          :attachments="message.attachments"
        />
      </div>
    </div>
  </article>
</template>

<script setup>
import { useI18n } from 'vue-i18n'
import BubbleAttachmentPreview from '@main/features/conversation/message/attachment/BubbleAttachmentPreview.vue'
import { formatMessageTimestamp } from '@shared-ui/utils/datetime.js'

defineProps({
  message: { type: Object, required: true }
})

const { locale } = useI18n()
</script>
