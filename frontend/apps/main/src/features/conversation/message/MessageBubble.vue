<template>
  <article
    class="group mb-[22px] flex gap-2.5 text-left"
    :class="{ 'flex-row-reverse': isOutgoing }"
  >
    <Avatar class="mt-0.5 size-7 shrink-0 rounded-[7px]">
      <AvatarImage :src="getAvatar" />
      <AvatarFallback class="rounded-[7px] font-mono text-xs font-medium">
        {{ avatarFallback }}
      </AvatarFallback>
    </Avatar>

    <div
      class="min-w-0 flex-1"
      :class="{ 'flex flex-col items-end': isOutgoing, 'pr-[38px]': !isOutgoing, 'pl-[38px]': isOutgoing }"
    >
      <!-- Sender Name -->
      <div
        class="mb-1.5 flex w-full items-baseline gap-2"
        :class="{ 'justify-end': isOutgoing }"
      >
        <router-link
          v-if="!isOutgoing"
          :to="{ name: 'contact-detail', params: { id: message.author?.id } }"
          :class="AUTHOR_LINK_CLASS"
        >
          {{ getFullName }}
        </router-link>
        <router-link
          v-else-if="canManageAI"
          :to="aiAssistantRoute"
          :class="AUTHOR_LINK_CLASS"
        >
          {{ getFullName }}
        </router-link>
        <router-link
          v-else-if="canManageUsers"
          :to="{ name: 'edit-agent', params: { id: message.author?.id } }"
          :class="AUTHOR_LINK_CLASS"
        >
          {{ getFullName }}
        </router-link>
        <strong v-else class="text-[13px] font-semibold text-ink">
          {{ getFullName }}
        </strong>
        <Tooltip>
          <TooltipTrigger as-child>
            <time
              :datetime="message.created_at"
              class="shrink-0 font-mono text-xs text-muted-foreground"
            >
              {{ formatMessageTimestamp(message.created_at) }}
            </time>
          </TooltipTrigger>
          <TooltipContent>
            <p>{{ formatFullTimestamp(message.created_at) }}</p>
          </TooltipContent>
        </Tooltip>

        <!-- Delete note menu (private notes, appears on hover) -->
        <div
          v-if="canDeleteNote"
          class="flex-shrink-0 transition-opacity duration-200 can-hover:opacity-0 can-hover:group-hover:opacity-100 focus-within:!opacity-100"
        >
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
              <Button variant="ghost" class="size-6 p-0 text-muted-foreground">
                <MoreHorizontal class="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem
                class="text-destructive focus:text-destructive"
                @click="alertOpen = true"
              >
                <Trash2 class="mr-2 h-4 w-4" />
                {{ t('conversation.deletePrivateNote') }}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      <!-- Message Bubble -->
      <div
        class="message-bubble relative flex max-w-full min-w-0 flex-col rounded-lg border px-3 py-2.5 text-[13px] leading-[1.6]"
        :class="bubbleClasses"
      >
          <div v-if="isDeleted" class="text-sm italic text-muted-foreground">
            {{ message.content }}
          </div>
          <template v-else>
            <!-- Source marker (e.g. GitLab comment) -->
            <div v-if="message.meta?.source_label" class="mb-1 text-xs italic text-muted-foreground">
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
                class="mb-1 native-html whitespace-pre-wrap"
                :class="{ 'mb-3': message.attachments.length > 0 }"
              >
                {{ sanitizedContent }}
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
                  class="mb-1 native-html break-words"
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

            <!-- Status Icons (outgoing only) -->
            <div v-if="isOutgoing" class="flex items-center space-x-2 mt-2 self-end">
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
          </template>
      </div>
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
const AUTHOR_LINK_CLASS = 'cursor-pointer text-[13px] font-semibold text-ink hover:underline'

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
  Maximize2,
  Trash2,
  MoreHorizontal
} from 'lucide-vue-next'
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem
} from '@shared-ui/components/ui/dropdown-menu'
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
import { Button } from '@shared-ui/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { formatMessageTimestamp, formatFullTimestamp } from '@shared-ui/utils/datetime.js'
import { formatPersonName } from '@shared-ui/utils/string'
import { Avatar, AvatarFallback, AvatarImage } from '@shared-ui/components/ui/avatar'
import { Letter } from 'vue-letter'
import { allowedCssProperties } from 'lettersanitizer'
import ImageLightbox from '@/components/ImageLightbox.vue'
import BubbleAttachmentPreview from '@main/features/conversation/message/attachment/BubbleAttachmentPreview.vue'
import CSATResponseDisplay from './CSATResponseDisplay.vue'
import api from '@main/api'
import { containsQuoteMarkers, isQuoteOnly } from '@shared-ui/utils/quotedContent.js'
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
  measureExpandable()

  // Email HTML images change height after initial paint - re-measure on load.
  const imgs = contentWrapperEl.value?.querySelectorAll?.('img') ?? []
  imgs.forEach((img) => {
    if (!img.complete) img.addEventListener('load', measureExpandable, { once: true })
  })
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
const { t } = useI18n()
const userStore = useUserStore()

const alertOpen = ref(false)

const deleteNote = () => {
  const conversationUUID = convStore.current?.uuid
  if (!conversationUUID) return
  convStore.deleteMessage(conversationUUID, props.message.uuid)
  alertOpen.value = false
}

const isSystemUser = computed(() => props.message.author?.email === 'System')
const isAIAssistant = computed(() => props.message.author?.type === 'ai_assistant')
const canManageUsers = computed(
  () => !isSystemUser.value && !isAIAssistant.value && userStore.can('users:manage')
)
const canManageAI = computed(() => isAIAssistant.value && userStore.can('ai:manage'))
const aiAssistantRoute = computed(() => {
  const id = props.message.meta?.ai_assistant_id
  return id ? { name: 'edit-ai-assistant', params: { id } } : { name: 'ai-assistants' }
})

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

const getFullName = computed(() => {
  const author = props.message.author ?? { first_name: 'User', last_name: '' }
  return formatPersonName(author) || 'User'
})

const getAvatar = computed(() => {
  return props.message.author?.avatar_url || ''
})

const avatarFallback = computed(() => {
  const firstName = props.message.author?.first_name ?? (isOutgoing.value ? 'A' : 'U')
  return firstName.toUpperCase().substring(0, 2)
})

const allowedSchemas = ['cid', 'https', 'http', 'mailto']

// vue-letter skips its own href schema check once a rewrite hook is set.
const rewriteMessageLink = (href) => {
  if (href.startsWith('/') && !href.startsWith('//')) return `${window.location.origin}${href}`
  return allowedSchemas.includes(href.toLowerCase().split(':')[0]) ? href : ''
}

const safeSourceURL = computed(() => {
  const href = props.message.meta?.source_url
  if (!href) return ''
  const scheme = href.toLowerCase().split(':')[0]
  return allowedSchemas.includes(scheme) ? href : ''
})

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

const sanitizedContent = computed(() => {
  if (props.message.meta?.is_csat) {
    return t('globals.messages.pleaseRateConversation')
  }
  const content = props.message.content || ''
  if (props.message.content_type === 'text') return content.replace(/^[\s\u00a0]+|[\s\u00a0]+$/g, '')
  const html = content
    .replace(STRIKE_OPEN_TAG, '<span style="text-decoration: line-through">')
    .replace(STRIKE_CLOSE_TAG, '</span>')
  return trimHtmlEdges(html)
})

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
const canDeleteNote = computed(
  () =>
    isPrivateMessage.value &&
    !isDeleted.value &&
    (props.message.sender_id === userStore.userID || userStore.hasAdminRole)
)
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
}
</style>
