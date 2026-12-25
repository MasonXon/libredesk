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
          <div v-if="enhancedHtml" ref="messageContentEl" class="native-html break-words">
            <Letter
              :html="enhancedHtml"
              :allowedSchemas="allowedSchemas"
              :rewriteExternalLinks="rewritePortalLink"
              :allowed-css-properties="extendedCssProperties"
              class="native-html break-words"
            />
          </div>
          <div v-else class="whitespace-pre-wrap break-words">
            <MessageTextBody :content="message.text" surface="portal" />
          </div>

          <div v-if="linkPreviews.length" class="mb-4 mt-4 flex max-w-full flex-col gap-2.5">
            <MessageLinkPreview
              v-for="preview in linkPreviews"
              :key="preview.url"
              :preview="preview"
              surface="portal"
            />
          </div>

          <BubbleAttachmentPreview
            v-if="nonInlineAttachments.length"
            class="mt-2"
            :attachments="nonInlineAttachments"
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
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Letter } from 'vue-letter'
import { allowedCssProperties } from 'lettersanitizer'
import { Avatar, AvatarFallback } from '@shared-ui/components/ui/avatar'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { formatMessageTimestamp, formatFullTimestamp } from '@shared-ui/utils/datetime.js'
import {
  collectPreviewUrls,
  enhanceHtmlBody,
  prepareRenderedImages,
  proxyHtmlImages,
  rewriteMessageLink as rewriteSafeLink
} from '@shared-ui/utils/messageBody.js'
import { trimHtmlEdges } from '@shared-ui/utils/messageTrim.js'
import BubbleAttachmentPreview from '@main/features/conversation/message/attachment/BubbleAttachmentPreview.vue'
import MessageLinkPreview from '@main/features/conversation/message/MessageLinkPreview.vue'
import MessageTextBody from '@main/features/conversation/message/MessageTextBody.vue'
import { useLinkPreviews } from '@main/composables/useLinkPreviews.js'

const props = defineProps({
  message: { type: Object, required: true }
})

const { locale } = useI18n()

const IMAGE_PROXY_PATH = '/api/v1/portal/link-previews/image'
const allowedSchemas = ['cid', 'https', 'http', 'mailto']
const extendedCssProperties = [...allowedCssProperties, 'transform', 'transform-origin']

const enhancedHtml = computed(() => {
  if (!props.message.html) return ''
  return proxyHtmlImages(enhanceHtmlBody(trimHtmlEdges(props.message.html)), IMAGE_PROXY_PATH)
})
const previewUrls = computed(() =>
  collectPreviewUrls(props.message.html ? enhancedHtml.value : props.message.text || '', {
    max: 3
  })
)
const { previews } = useLinkPreviews(previewUrls, 'portal')
const linkPreviews = computed(() =>
  previews.value.filter(
    (preview) =>
      preview.kind === 'image' ||
      Boolean(preview.title || preview.description || preview.image_url)
  )
)

const rewritePortalLink = (href) => rewriteSafeLink(href, allowedSchemas)

const nonInlineAttachments = computed(() =>
  (props.message.attachments || []).filter((attachment) => attachment.disposition !== 'inline')
)

const messageContentEl = ref(null)
const preparedImages = new WeakSet()

const prepareImages = () =>
  prepareRenderedImages(messageContentEl.value, IMAGE_PROXY_PATH, preparedImages)

watch(
  enhancedHtml,
  async () => {
    await nextTick()
    prepareImages()
  }
)

onMounted(async () => {
  await nextTick()
  prepareImages()
})

const avatarLabel = computed(() =>
  (props.message.author_name || '').trim().charAt(0).toUpperCase()
)
</script>
