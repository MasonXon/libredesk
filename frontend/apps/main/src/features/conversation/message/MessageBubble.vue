<template>
  <article class="group text-left">
    <div class="flex gap-2.5" :class="{ 'flex-row-reverse': isOutgoing }">
      <Avatar class="size-7 shrink-0 rounded-[7px]">
        <AvatarImage :src="getAvatar" />
        <AvatarFallback class="rounded-[7px] font-mono text-xs font-medium">
          {{ avatarFallback }}
        </AvatarFallback>
      </Avatar>

      <div
        class="flex min-w-0 max-w-[66.667%] flex-1 flex-col"
        :class="isOutgoing ? 'items-end pr-5' : 'items-start'"
      >
        <!-- Message Bubble -->
        <div class="relative max-w-full">
          <div
            class="message-bubble relative flex max-w-full min-w-0 flex-col rounded-lg border px-3 py-2.5 text-[13px] leading-[1.6]"
            :class="bubbleClasses"
          >
            <div v-if="isDeleted" class="text-sm italic text-muted-foreground">
              {{ message.content }}
            </div>
            <template v-else>
              <!-- Source marker (e.g. GitLab comment) -->
              <div v-if="message.meta?.source_label" :class="SOURCE_LABEL_CLASS">
                {{ message.meta.source_label }}
                <a
                  v-if="safeSourceURL"
                  :href="safeSourceURL"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="ml-1 underline hover:text-foreground"
                >
                  {{ safeSourceURL }}
                </a>
              </div>
              <!-- Older syncs baked the same marker into the body text. -->
              <div v-else-if="inlineSourceLabel" :class="SOURCE_LABEL_CLASS">
                {{ inlineSourceLabel }}
              </div>

              <!-- Message Content -->
              <div
                v-if="message.meta?.wa_unsupported"
                class="mb-1 text-muted-foreground italic text-sm"
              >
                {{ t('conversation.whatsapp.unsupportedMessage') }}
              </div>
              <div
                v-else
                ref="contentWrapperEl"
                class="relative"
                :class="{ 'max-h-[400px] overflow-hidden': isExpandable && !isExpanded }"
              >
                <div
                  v-if="message.content_type === 'text' && sanitizedContent"
                  ref="messageContentEl"
                  @click="onMessageContentClick"
                  class="native-html whitespace-pre-wrap"
                  :class="{ 'mb-3': message.attachments.length > 0 }"
                >
                  <MessageTextBody :content="sanitizedContent" surface="agent" />
                </div>
                <div
                  v-else-if="message.content_type !== 'text' && sanitizedContent"
                  ref="messageContentEl"
                  @click="onMessageContentClick"
                  :class="{
                    'email-light-canvas': !isOutgoing && convStore.current?.inbox_channel === 'email'
                  }"
                >
                  <Letter
                    :html="sanitizedContent"
                    :allowedSchemas="allowedSchemas"
                    :rewriteExternalLinks="rewriteMessageLink"
                    :allowed-css-properties="extendedCssProperties"
                    class="native-html break-words"
                    :class="{ 'mb-3': message.attachments.length > 0 }"
                  />
                </div>

                <div
                  v-if="isExpandable && !isExpanded"
                  class="absolute left-0 right-0 bottom-0 h-24 flex items-end justify-center pointer-events-none"
                  :class="
                    message.private
                      ? 'bg-gradient-to-t from-warning-soft via-warning-soft/90 to-transparent'
                      : isOutgoing
                        ? 'bg-gradient-to-t from-primary-soft via-primary-soft/90 to-transparent'
                        : 'bg-gradient-to-t from-surface-2 via-surface-2/90 to-transparent'
                  "
                >
                  <button
                    type="button"
                    @click="isExpanded = true"
                    class="pointer-events-auto flex items-center gap-1.5 text-xs font-medium text-foreground bg-accent hover:bg-accent/80 border border-border rounded-full px-3 py-1 mb-1 transition-colors duration-200"
                  >
                    <Maximize2 :size="12" />
                    {{ t('globals.terms.expand') }}
                  </button>
                </div>
              </div>

              <div
                v-if="linkPreviews.length"
                class="mt-4 mb-3 flex max-w-full flex-col gap-2.5"
              >
                <MessageLinkPreview
                  v-for="preview in linkPreviews"
                  :key="preview.url"
                  :preview="preview"
                  surface="agent"
                />
              </div>

              <ImageLightbox
                v-model="inlineLightboxOpen"
                :images="inlineImages"
                :start-index="inlineLightboxIndex"
              />

              <!-- Quoted Text Toggle (incoming only) -->
              <div
                v-if="!isOutgoing && hasQuotedContent"
                @click="toggleQuote"
                class="text-xs cursor-pointer text-muted-foreground px-2 py-1 w-max hover:bg-muted hover:text-foreground rounded-md transition-colors duration-200"
              >
                {{ showQuotedText ? t('conversation.hideQuotedText') : t('conversation.showQuotedText') }}
              </div>

              <!-- Attachments -->
              <BubbleAttachmentPreview :attachments="nonInlineAttachments" />

              <!-- CSAT Response -->
              <CSATResponseDisplay :message="message" />

              <!-- Spinner for Pending Messages (outgoing only) -->
              <Spinner v-if="pendingSpinner" size="sm" />
            </template>
          </div>

          <!-- Status icons sit outside the bubble so they add no empty line -->
          <div
            v-if="isOutgoing"
            class="absolute left-full top-1/2 ml-1 flex -translate-y-1/2 flex-col items-center gap-1"
          >
            <Lock :size="12" v-if="isPrivateMessage" class="text-muted-foreground" />
            <Tooltip v-if="deliveryStatus">
              <TooltipTrigger :aria-label="deliveryStatusLabel">
                <CheckCheck
                  v-if="deliveryStatus === 'delivered' || deliveryStatus === 'read'"
                  :size="14"
                  :class="deliveryStatus === 'read' ? 'text-success' : 'text-muted-foreground'"
                  aria-hidden="true"
                />
                <Check v-else :size="14" class="text-success" aria-hidden="true" />
              </TooltipTrigger>
              <TooltipContent>
                <p>{{ deliveryStatusLabel }}</p>
              </TooltipContent>
            </Tooltip>
            <span
              v-if="deliveryStatus"
              class="sr-only"
              role="status"
              aria-live="polite"
              aria-atomic="true"
            >
              {{ deliveryStatusLabel }}
            </span>
            <Tooltip v-if="message.meta?.continuity_emailed">
              <TooltipTrigger>
                <Mail :size="12" class="text-muted-foreground" />
              </TooltipTrigger>
              <TooltipContent>
                <p>{{ t('conversation.sentViaEmail') }}</p>
              </TooltipContent>
            </Tooltip>
            <Tooltip v-if="sendFailureReason">
              <TooltipTrigger>
                <CircleAlert :size="12" class="text-destructive" />
              </TooltipTrigger>
              <TooltipContent>
                <p class="max-w-xs break-words">{{ sendFailureReason }}</p>
              </TooltipContent>
            </Tooltip>
            <RotateCcw
              size="12"
              @click="retryMessage(message)"
              class="cursor-pointer text-muted-foreground hover:text-foreground transition-colors duration-200"
              v-if="showRetry"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- Timestamp, below the bubble and aligned to its edge -->
    <div class="mt-1 flex items-baseline gap-2" :class="isOutgoing ? 'justify-end pr-[58px]' : 'pl-[38px]'">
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

  <AlertDialog :open="alertOpen" @update:open="alertOpen = $event">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ t('globals.messages.areYouAbsolutelySure') }}</AlertDialogTitle>
        <AlertDialogDescription>
          {{ t('conversation.deletePrivateNoteConfirmation') }}
        </AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ t('globals.messages.cancel') }}</AlertDialogCancel>
        <AlertDialogAction variant="destructive" @click="deleteNote">{{ t('globals.messages.delete') }}</AlertDialogAction>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script setup>
import { computed, ref, onMounted, nextTick, watch } from 'vue'
import { useConversationStore } from '@main/stores/conversation'
import { useUserStore } from '@main/stores/user'
import { useI18n } from 'vue-i18n'
import {
  Lock,
  Mail,
  RotateCcw,
  Check,
  CheckCheck,
  CircleAlert,
  Maximize2
} from 'lucide-vue-next'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle
} from '@shared-ui/components/ui/alert-dialog'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { formatMessageTimestamp, formatFullTimestamp } from '@shared-ui/utils/datetime.js'
import { Avatar, AvatarFallback, AvatarImage } from '@shared-ui/components/ui/avatar'
import { Letter } from 'vue-letter'
import { allowedCssProperties } from 'lettersanitizer'
import ImageLightbox from '@/components/ImageLightbox.vue'
import BubbleAttachmentPreview from '@main/features/conversation/message/attachment/BubbleAttachmentPreview.vue'
import CSATResponseDisplay from './CSATResponseDisplay.vue'
import MessageLinkPreview from './MessageLinkPreview.vue'
import MessageTextBody from './MessageTextBody.vue'
import api from '@main/api'
import { containsQuoteMarkers, isQuoteOnly } from '@shared-ui/utils/quotedContent.js'
import {
  collectPreviewUrls,
  enhanceHtmlBody,
  prepareRenderedImages,
  proxyHtmlImages,
  rewriteMessageLink as rewriteSafeLink
} from '@shared-ui/utils/messageBody.js'
import { useLinkPreviews } from '@main/composables/useLinkPreviews.js'
import { getMessageDeliveryStatus } from './messageDeliveryStatus.js'
import { delayedLoading } from '@main/utils/delayed-loading'

const extendedCssProperties = [...allowedCssProperties, 'transform', 'transform-origin']
// The sanitizer has no strikethrough tag, so these are rewritten to a styled span it keeps.
const STRIKE_OPEN_TAG = /<(s|del|strike)(?=[\s>])[^>]*>/gi
const STRIKE_CLOSE_TAG = /<\/(s|del|strike)\s*>/gi

const COLLAPSE_THRESHOLD_PX = 400

const contentWrapperEl = ref(null)
const isExpandable = ref(false)
const isExpanded = ref(false)

const measureExpandable = () => {
  const el = contentWrapperEl.value
  if (!el) return
  isExpandable.value = el.scrollHeight > COLLAPSE_THRESHOLD_PX
}

onMounted(async () => {
  await nextTick()
  enhanceRenderedImages()
  measureExpandable()
})

const props = defineProps({
  message: Object,
  direction: {
    type: String,
    validator: (v) => ['incoming', 'outgoing'].includes(v)
  },
  groupWithPrev: {
    type: Boolean,
    default: false
  },
  groupWithNext: {
    type: Boolean,
    default: false
  }
})

const convStore = useConversationStore()
const { t, locale } = useI18n()
const userStore = useUserStore()

const alertOpen = ref(false)

const deleteNote = () => {
  const conversationUUID = convStore.current?.uuid
  if (!conversationUUID) return
  convStore.deleteMessage(conversationUUID, props.message.uuid)
  alertOpen.value = false
}

const isOutgoing = computed(() => props.direction === 'outgoing')
const pendingSpinner = ref(false)

watch(
  () => isOutgoing.value && props.message.status === 'pending',
  (pending, _, onCleanup) => {
    if (!pending) {
      pendingSpinner.value = false
      return
    }
    const guard = delayedLoading(pendingSpinner, 'value', 100 /** delayMs **/, 0 /** minVisibleMs **/)
    onCleanup(guard.cancel)
  },
  { immediate: true }
)

const getAvatar = computed(() => {
  return props.message.author?.avatar_url || ''
})

const avatarFallback = computed(() => {
  const firstName = props.message.author?.first_name ?? (isOutgoing.value ? 'A' : 'U')
  return firstName.toUpperCase().substring(0, 2)
})

const allowedSchemas = ['cid', 'https', 'http', 'mailto']
const IMAGE_PROXY_PATH = '/api/v1/link-previews/image'

// vue-letter skips its own href schema check once a rewrite hook is set.
const rewriteMessageLink = (href) => rewriteSafeLink(href, allowedSchemas)

const safeSourceURL = computed(() => {
  const href = props.message.meta?.source_url
  if (!href) return ''
  const scheme = href.toLowerCase().split(':')[0]
  return allowedSchemas.includes(scheme) ? href : ''
})

// Older GitLab/GitHub syncs put "X \u5728 GitLab \u8bc4\u8bba\uff1a" at the top of the body
// instead of meta.source_label, so lift it out before rendering the text.
const SOURCE_LABEL_CLASS = 'mb-0.5 text-[11px] italic leading-snug text-muted-foreground'
const INLINE_SOURCE_LABEL = /^(.{1,120}?(?:\u5728\s*GitLab|\u5728\s*GitHub)\s*\u8bc4\u8bba\s*[:\uff1a])[ \t]*\r?\n+/

const BLANK_TEXT = /^[\s\u00a0]*$/

const isBlankNode = (node) => {
  if (node.nodeType === Node.TEXT_NODE) return BLANK_TEXT.test(node.textContent)
  if (node.nodeType !== Node.ELEMENT_NODE) return false
  if (node.tagName === 'BR') return true
  const embedded = node.querySelector('img, video, audio, iframe, table, hr')
  return !embedded && BLANK_TEXT.test(node.textContent)
}

// Mail clients wrap bodies in empty line breaks; dropping them keeps bubbles tight to their text.
const trimBlankEdges = (parent) => {
  while (parent.firstChild && isBlankNode(parent.firstChild)) parent.firstChild.remove()
  while (parent.lastChild && isBlankNode(parent.lastChild)) parent.lastChild.remove()
  if (parent.firstElementChild) trimBlankEdges(parent.firstElementChild)
  if (parent.lastElementChild && parent.lastElementChild !== parent.firstElementChild) {
    trimBlankEdges(parent.lastElementChild)
  }
}

const trimTextEdges = (body) => {
  const walker = body.ownerDocument.createTreeWalker(body, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  const first = nodes[0]
  const last = nodes[nodes.length - 1]
  if (first) first.textContent = first.textContent.replace(/^[\s\u00a0]+/, '')
  if (last) last.textContent = last.textContent.replace(/[\s\u00a0]+$/, '')
}

const trimHtmlEdges = (html) => {
  const doc = new DOMParser().parseFromString(String(html), 'text/html')
  trimBlankEdges(doc.body)
  trimTextEdges(doc.body)
  return doc.body.innerHTML
}

const INLINE_SOURCE_TEXT = /^(.{1,120}?(?:\u5728\s*GitLab|\u5728\s*GitHub)\s*\u8bc4\u8bba\s*[:\uff1a])\s*$/

// In HTML bodies the label is the first line, followed by the <br>s that
// separated it from the comment itself.
const splitInlineSourceHtml = (html) => {
  const doc = new DOMParser().parseFromString(String(html), 'text/html')
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT)
  let lead = null
  while (walker.nextNode()) {
    if (!BLANK_TEXT.test(walker.currentNode.textContent)) {
      lead = walker.currentNode
      break
    }
  }
  const match = lead?.textContent.match(INLINE_SOURCE_TEXT)
  if (!match) return null
  const body = lead.parentNode
  lead.remove()
  while (
    body.firstChild &&
    (body.firstChild.nodeName === 'BR' || BLANK_TEXT.test(body.firstChild.textContent))
  ) {
    body.firstChild.remove()
  }
  return { label: match[1], body: doc.body.innerHTML }
}

const inlineSource = computed(() => {
  if (props.message.meta?.source_label) return null
  const content = props.message.content || ''
  if (props.message.content_type !== 'text') return splitInlineSourceHtml(content)
  const text = content.trimStart()
  const match = text.match(INLINE_SOURCE_LABEL)
  return match ? { label: match[1], body: text.slice(match[0].length) } : null
})
const inlineSourceLabel = computed(() => inlineSource.value?.label || '')

const sanitizedContent = computed(() => {
  if (props.message.meta?.is_csat) {
    return t('globals.messages.pleaseRateConversation')
  }
  const content = inlineSource.value?.body ?? props.message.content ?? ''
  if (props.message.content_type === 'text') return content.replace(/^[\s\u00a0]+|[\s\u00a0]+$/g, '')
  const html = content
    .replace(STRIKE_OPEN_TAG, '<span style="text-decoration: line-through">')
    .replace(STRIKE_CLOSE_TAG, '</span>')
  return proxyHtmlImages(
    enhanceHtmlBody(trimHtmlEdges(html)),
    IMAGE_PROXY_PATH
  )
})

const previewUrls = computed(() =>
  collectPreviewUrls(sanitizedContent.value, { max: 3 })
)
const { previews } = useLinkPreviews(previewUrls, 'agent')
const linkPreviews = computed(() =>
  previews.value.filter(
    (preview) =>
      preview.kind === 'image' ||
      Boolean(preview.title || preview.description || preview.image_url)
  )
)

const nonInlineAttachments = computed(() =>
  props.message.attachments.filter((attachment) => attachment.disposition !== 'inline')
)

const bubbleClasses = computed(() => ({
  'border-dashed border-warning/40 bg-warning-soft text-warning':
    isOutgoing.value && props.message.private,
  'border-primary-border bg-primary-soft text-ink': isOutgoing.value && !props.message.private,
  'border-border bg-surface-2 text-ink-soft': !isOutgoing.value,
  'opacity-50 animate-pulse': isOutgoing.value && props.message.status === 'pending',
  'border-destructive': isOutgoing.value && props.message.status === 'failed',
  'show-quoted-text': !isOutgoing.value && showQuotedText.value,
  'hide-quoted-text': !isOutgoing.value && !showQuotedText.value
}))

const isPrivateMessage = computed(() => isOutgoing.value && props.message.private)
const isDeleted = computed(() => !!props.message.meta?.deleted_at)
const deliveryStatus = computed(() =>
  getMessageDeliveryStatus(props.message, props.direction, convStore.current)
)
const deliveryStatusLabel = computed(() => {
  if (deliveryStatus.value === 'read') return t('globals.terms.read')
  if (deliveryStatus.value === 'delivered') return t('globals.terms.delivered')
  return t('globals.terms.sent')
})
const showRetry = computed(() => isOutgoing.value && props.message.status === 'failed' && props.message.sender_id === userStore.userID)

const sendFailureReason = computed(() =>
  props.message.status === 'failed' ? props.message.meta?.provider_failure_reason : null
)

const retryMessage = (msg) => {
  api.retryMessage(convStore.current.uuid, msg.uuid)
}

// A quote-only reply would otherwise render as a blank bubble hiding its
// inline images, so those start expanded.
const showQuotedText = ref(isQuoteOnly(sanitizedContent.value))
const hasQuotedContent = computed(
  () => !isOutgoing.value && containsQuoteMarkers(sanitizedContent.value)
)
const toggleQuote = () => {
  showQuotedText.value = !showQuotedText.value
}

// Enumerate from rendered DOM (not HTML source) to inherit vue-letter's
// sanitization and dodge regex parsing of attributes containing '>'.
const messageContentEl = ref(null)
const inlineLightboxOpen = ref(false)
const inlineLightboxIndex = ref(0)
const inlineImages = ref([])
const preparedImages = new WeakSet()

const enhanceRenderedImages = () => {
  const root = messageContentEl.value
  if (!root) return
  const images = root.querySelectorAll?.('img') ?? []
  images.forEach((image) => {
    if (!image.complete) image.addEventListener('load', measureExpandable, { once: true })
  })
  if (props.message.content_type === 'text') return
  prepareRenderedImages(root, IMAGE_PROXY_PATH, preparedImages, measureExpandable)
}

watch(
  sanitizedContent,
  async () => {
    await nextTick()
    enhanceRenderedImages()
    measureExpandable()
  }
)

// Re-walk on click instead of caching - cheaper than watching sanitizedContent
// and always reflects what the user actually sees.
const refreshInlineImages = () => {
  const root = messageContentEl.value
  if (!root) {
    inlineImages.value = []
    return
  }
  inlineImages.value = Array.from(root.querySelectorAll('img'))
    .map((el) => ({ url: el.getAttribute('src'), name: el.getAttribute('alt') || '' }))
    .filter((img) => img.url)
}

const onMessageContentClick = (event) => {
  // closest('img') so clicks on <a><img></a> wrappers still resolve.
  const img = event.target?.closest?.('img')
  if (!img || !messageContentEl.value?.contains(img)) return

  // Suppress anchor navigation so the lightbox can take over.
  const wrappingAnchor = img.closest('a')
  if (wrappingAnchor && messageContentEl.value.contains(wrappingAnchor)) {
    event.preventDefault()
  }

  refreshInlineImages()
  const src = img.getAttribute('src')
  const idx = inlineImages.value.findIndex((entry) => entry.url === src)
  inlineLightboxIndex.value = idx >= 0 ? idx : 0
  inlineLightboxOpen.value = true
}

</script>

<style scoped lang="scss">
.message-bubble {
  min-width: 0;
  padding: 10px 12px;
  border-radius: 8px;
  box-shadow: none;
}

/* Email HTML ships its own sizes (plain-text mails use pre + font-size: medium), so normalise it to the thread type scale. */
.message-bubble :deep(.native-html),
.message-bubble :deep(.native-html *) {
  font-size: 13px !important;
  line-height: 1.6 !important;
}

/* Mail bodies carry paragraph margins; drop the outer ones so both paddings read equal. */
.message-bubble :deep(.native-html > :first-child) {
  margin-top: 0 !important;
}

.message-bubble :deep(.native-html > :last-child) {
  margin-bottom: 0 !important;
}

.message-bubble :deep(.native-html pre) {
  margin: 0 !important;
  padding: 0 !important;
  background: transparent !important;
  font-family: inherit !important;
}

.native-html :deep(img) {
  max-width: 100%;
  height: auto;
  cursor: zoom-in;
  margin: 0.75rem 0;
}
</style>
