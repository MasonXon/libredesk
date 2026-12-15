<template>
  <article class="group text-left">
    <div class="flex gap-2.5" :class="{ 'flex-row-reverse': !message.is_agent }">
      <Avatar class="size-7 shrink-0 rounded-[7px]" :title="message.author_name">
        <AvatarFallback class="rounded-[7px] font-mono text-xs font-medium">
          {{ avatarLabel }}
        </AvatarFallback>
      </Avatar>

      <div
        class="flex min-w-0 max-w-[66.667%] flex-1 flex-col"
        :class="message.is_agent ? 'items-start' : 'items-end pr-5'"
      >
        <div
          class="relative flex max-w-full min-w-0 flex-col rounded-lg border px-3 py-2.5 text-[13px] leading-[1.6]"
          :class="
            message.is_agent
              ? 'border-border bg-surface-2 text-ink-soft'
              : 'border-primary-border bg-primary-soft text-ink'
          "
        >
          <div v-if="message.html" class="native-html break-words" v-html="message.html"></div>
          <p v-else class="whitespace-pre-wrap break-words">{{ message.text }}</p>

          <BubbleAttachmentPreview
            v-if="message.attachments?.length"
            class="mt-2"
            :attachments="message.attachments"
          />
        </div>
      </div>
    </div>

    <div
      class="mt-1 flex items-baseline gap-2"
      :class="message.is_agent ? 'pl-[38px]' : 'justify-end pr-[58px]'"
    >
      <Tooltip>
        <TooltipTrigger as-child>
          <time
            :datetime="message.created_at"
            class="shrink-0 font-mono text-[11px] text-muted-foreground opacity-70"
          >
            {{ formatMessageTimestamp(message.created_at, locale) }}
          </time>
        </TooltipTrigger>
        <TooltipContent>
          <p>{{ formatFullTimestamp(message.created_at, locale) }}</p>
        </TooltipContent>
      </Tooltip>
    </div>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Avatar, AvatarFallback } from '@shared-ui/components/ui/avatar'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { formatMessageTimestamp, formatFullTimestamp } from '@shared-ui/utils/datetime.js'
import BubbleAttachmentPreview from '@main/features/conversation/message/attachment/BubbleAttachmentPreview.vue'

const props = defineProps({
  message: { type: Object, required: true }
})

const { locale } = useI18n()

const avatarLabel = computed(() =>
  (props.message.author_name || '').trim().charAt(0).toUpperCase()
)
</script>
