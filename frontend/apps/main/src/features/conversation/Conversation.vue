<template>
  <div class="flex h-full min-h-0 flex-col">
    <!-- Header -->
    <div
      class="grid shrink-0 grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1 border-b border-border px-3 py-2.5 max-sm:grid-cols-1"
    >
      <div class="flex min-w-0 items-center gap-1">
        <Button
          v-if="isMobile"
          variant="ghost"
          class="w-11 h-11 lg:w-8 lg:h-8 p-0 shrink-0 -ml-2 lg:-ml-1"
          :aria-label="t('globals.messages.back')"
          @click="goBackToList"
        >
          <ChevronLeft class="w-4 h-4" />
        </Button>
        <h2 class="min-w-0 truncate text-base font-semibold tracking-[-0.02em] text-ink" :title="headerTitle">
          {{ headerTitle }}
        </h2>
        <Tooltip v-if="canRewriteTitle && conversationStore.current">
          <TooltipTrigger as-child>
            <button
              type="button"
              class="-ml-0.5 flex size-5 shrink-0 items-center justify-center self-center rounded text-muted-foreground/60 transition-colors hover:text-ink focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:opacity-40"
              :disabled="isRewritingTitle"
              :aria-label="t('conversation.rewriteTitle')"
              @click="rewriteTitle"
            >
              <Loader2 v-if="isRewritingTitle" class="size-3 animate-spin" aria-hidden="true" />
              <Sparkles v-else class="size-3" :stroke-width="1.75" aria-hidden="true" />
            </button>
          </TooltipTrigger>
          <TooltipContent>{{ t('conversation.rewriteTitle') }}</TooltipContent>
        </Tooltip>
      </div>
      <p class="col-start-1 min-w-0 truncate text-xs text-muted-foreground" :title="headerByline">
        {{ headerByline }}
      </p>
      <div
        class="col-start-2 row-span-2 row-start-1 flex min-w-0 flex-wrap items-center justify-end gap-1.5 self-center max-sm:col-start-1 max-sm:row-span-1 max-sm:row-start-3 max-sm:justify-start"
      >
        <Tooltip v-if="isSnoozed && snoozedUntilLabel">
          <TooltipTrigger as-child>
            <span class="flex min-w-0 items-center gap-1 text-xs text-muted-foreground">
              <Clock :size="12" />
              <span class="truncate">{{ snoozedUntilLabel }}</span>
            </span>
          </TooltipTrigger>
          <TooltipContent>
            {{ t('conversation.snoozedUntil', { time: snoozedUntilLabel }) }}
          </TooltipContent>
        </Tooltip>
        <DropdownMenu>
          <DropdownMenuTrigger
            v-if="conversationStore.current?.status"
            class="flex h-11 max-w-[11rem] cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:h-7"
            :class="statusPillClass"
          >
            <span class="size-1.5 shrink-0 rounded-full" :class="statusDotClass" aria-hidden="true" />
            <span class="truncate">{{ localizeStatus(t, conversationStore.current?.status) }}</span>
            <ChevronDown class="size-3 shrink-0 opacity-60" aria-hidden="true" />
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem
              v-for="status in conversationStore.statusOptions"
              :key="status.value"
              @click="handleUpdateStatus(status.label)"
            >
              {{ localizeStatus(t, status.label) }}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button
              variant="ghost"
              :class="MOBILE_ICON_BUTTON_CLASS"
              :aria-label="t('globals.messages.moreActions')"
            >
              <MoreHorizontal class="w-4 h-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                {{ t('conversation.downloadTranscript') }}
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent>
                <DropdownMenuItem @click="downloadTranscript('txt')">
                  {{ t('globals.terms.plainText') }}
                </DropdownMenuItem>
                <DropdownMenuItem @click="downloadTranscript('pdf')">
                  {{ t('globals.terms.pdf') }}
                </DropdownMenuItem>
              </DropdownMenuSubContent>
            </DropdownMenuSub>
            <DropdownMenuItem
              v-if="userStore.can(perms.MESSAGES_WRITE_PRIVATE)"
              :disabled="isSummarizing"
              @click="summarize"
            >
              {{ t('conversation.summarize') }}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <button
          type="button"
          class="flex h-11 w-11 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:h-8 lg:w-8"
          :aria-label="t('copilot.details')"
          :aria-expanded="detailsOpen"
          @click="emitter.emit(EMITTER_EVENTS.CONVERSATION_SIDEBAR_TOGGLE)"
        >
          <PanelRightClose v-if="detailsOpen" :stroke-width="1.5" class="w-4 h-4" aria-hidden="true" />
          <PanelRightDashed v-else :stroke-width="1.5" class="w-4 h-4" aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Messages & reply box -->
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <MessageList class="min-h-0 flex-1 overflow-y-auto" />
      <WhatsAppComposer v-if="isWhatsAppChannel && canCompose" />
      <ReplyBox v-else-if="canCompose" />
    </div>
  </div>
</template>

<script setup>
defineOptions({ name: 'ConversationThread' })

const MOBILE_ICON_BUTTON_CLASS = 'w-11 h-11 lg:w-8 lg:h-8 p-0'

import { computed, ref, onMounted, onUnmounted } from 'vue'
import { useConversationStore } from '@main/stores/conversation'
import { useUserStore } from '@main/stores/user'
import { useAIAssistantStore } from '@main/stores/aiAssistant'
import {
  Clock,
  MoreHorizontal,
  ChevronDown,
  ChevronLeft,
  PanelRightDashed,
  PanelRightClose,
  Sparkles,
  Loader2
} from 'lucide-vue-next'
import { useRoute, useRouter } from 'vue-router'
import { useIsMobile } from '@shared-ui/composables'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger
} from '@shared-ui/components/ui/dropdown-menu'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { formatMessageTimestamp } from '@shared-ui/utils/datetime.js'
import { Button } from '@shared-ui/components/ui/button'
import MessageList from '@/features/conversation/message/MessageList.vue'
import ReplyBox from './ReplyBox.vue'
import WhatsAppComposer from './WhatsAppComposer.vue'
import { WHATSAPP_CHANNEL } from '@main/features/conversation/whatsappTemplate'
import { EMITTER_EVENTS, CONVERSATION_ACTIONS } from '@main/constants/emitterEvents.js'
import { useCommandPalette } from '@main/features/command/useCommandPalette'
import { SNOOZE_COMMAND } from '@main/features/command/providers/useConversationCommands'
import {
  CONVERSATION_DEFAULT_STATUSES,
  CONVERSATION_STATUS_DOT_CLASSES,
  CONVERSATION_STATUS_PILL_CLASSES
} from '@main/constants/conversation'
import { localizeStatus } from '@main/utils/conversationLabels'
import { useEmitter } from '@main/composables/useEmitter'
import { useI18n } from 'vue-i18n'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { downloadBlobResponse, parseBlobError } from '@shared-ui/utils/file'
import { printTranscript } from '@main/features/conversation/print-transcript'
import api from '@main/api'
import { permissions as perms } from '@main/constants/permissions.js'
defineProps({ detailsOpen: { type: Boolean, default: false } })
const conversationStore = useConversationStore()
const userStore = useUserStore()
const aiAssistantStore = useAIAssistantStore()
const emitter = useEmitter()
const palette = useCommandPalette()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const isMobile = useIsMobile()
const canCompose = computed(
  () => userStore.can(perms.MESSAGES_WRITE) || userStore.can(perms.MESSAGES_WRITE_PRIVATE)
)

const headerTitle = computed(
  () => conversationStore.current?.subject || conversationStore.currentContactName
)
const headerByline = computed(() => {
  const conversation = conversationStore.current || {}
  return [
    conversation.subject ? conversationStore.currentContactName : '',
    conversation.reference_number ? `#${conversation.reference_number}` : '',
    conversation.inbox_name || conversation.inbox_channel
  ]
    .filter(Boolean)
    .join(' · ')
})

// Each detail route is `<list route name>-conversation`.
const goBackToList = () => {
  const listName = String(route.name).replace(/-conversation$/, '')
  const params = { ...route.params }
  delete params.uuid
  const target = router.resolve({ name: listName, params })
  if (window.history.state?.back?.split('?')[0] === target.path) router.back()
  else router.push(target)
}

const statusKey = computed(() => String(conversationStore.current?.status || '').toLowerCase())

const statusDotClass = computed(
  () => CONVERSATION_STATUS_DOT_CLASSES[statusKey.value] || 'bg-muted-foreground'
)
const statusPillClass = computed(
  () => CONVERSATION_STATUS_PILL_CLASSES[statusKey.value] || 'border-border bg-surface-2 text-ink-soft'
)

const isSnoozed = computed(
  () => conversationStore.current?.status === CONVERSATION_DEFAULT_STATUSES.SNOOZED
)
const snoozedUntilLabel = computed(() =>
  conversationStore.current?.snoozed_until
    ? formatMessageTimestamp(conversationStore.current.snoozed_until, locale.value)
    : ''
)

const downloadTranscript = async (format = 'txt') => {
  const conversation = conversationStore.current
  if (!conversation) return
  try {
    const response = await api.getConversationTranscript(conversation.uuid)
    const filename = `transcript-${conversation.reference_number}`
    if (format === 'pdf') {
      await printTranscript(await response.data.text(), filename)
    } else {
      downloadBlobResponse(response, `${filename}.txt`)
    }
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(await parseBlobError(error)).message
    })
  }
}

const isWhatsAppChannel = computed(
  () => conversationStore.current?.inbox_channel === WHATSAPP_CHANNEL
)

const isSummarizing = ref(false)
const isRewritingTitle = ref(false)
const canRewriteTitle = computed(() => userStore.can(perms.MESSAGES_WRITE_PRIVATE))

const rewriteTitle = async () => {
  const conversation = conversationStore.current
  if (!conversation || isRewritingTitle.value) return
  try {
    isRewritingTitle.value = true
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'info',
      description: t('conversation.rewritingTitle')
    })
    const { data } = await api.aiRewriteConversationSubject({
      conversation_uuid: conversation.uuid
    })
    const result = data?.data || {}
    if (result.changed && result.subject) {
      conversationStore.mergeConversationUpdate({
        uuid: conversation.uuid,
        subject: result.subject
      })
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
        description: t('conversation.rewriteTitleUpdated')
      })
    } else {
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
        description: t('conversation.rewriteTitleKept')
      })
    }
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isRewritingTitle.value = false
  }
}

const summarize = async () => {
  const conversation = conversationStore.current
  if (!conversation || isSummarizing.value) return
  try {
    isSummarizing.value = true
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'info',
      description: t('conversation.summarizing')
    })
    await api.aiSummarizeConversation({ conversation_uuid: conversation.uuid })
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('conversation.summarizeAdded')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isSummarizing.value = false
  }
}

const handleUpdateStatus = (status) => {
  if (status === CONVERSATION_DEFAULT_STATUSES.SNOOZED) {
    palette.openPalette({ parent: SNOOZE_COMMAND })
    return
  }
  conversationStore.updateStatus(conversationStore.current.uuid, status)
}

const paletteActions = {
  [CONVERSATION_ACTIONS.DOWNLOAD_TRANSCRIPT]: downloadTranscript,
  [CONVERSATION_ACTIONS.DOWNLOAD_TRANSCRIPT_PDF]: () => downloadTranscript('pdf'),
  [CONVERSATION_ACTIONS.SUMMARIZE]: summarize
}
const onPaletteAction = (action) => paletteActions[action]?.()

onMounted(() => {
  emitter.on(EMITTER_EVENTS.CONVERSATION_ACTION, onPaletteAction)
  aiAssistantStore.loadAssistants()
})
onUnmounted(() => emitter.off(EMITTER_EVENTS.CONVERSATION_ACTION, onPaletteAction))
</script>
