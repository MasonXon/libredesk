<template>
  <div ref="detailContainerRef" class="relative h-full min-h-0">
    <ResizablePanelGroup
      v-if="showContent && panelGroupWidth > 0"
      direction="horizontal"
      class="h-full min-h-0"
      @layout="onLayoutChange"
    >
      <ResizablePanel
        :order="1"
        :min-size="55"
        class="min-w-0 overflow-hidden rounded-xl border border-border bg-card"
      >
        <div class="flex h-full min-h-0 flex-col">
          <div class="flex shrink-0 items-center gap-2 border-b border-border px-3 py-2.5">
            <Button
              v-if="isMobile"
              variant="ghost"
              class="-ml-2 h-11 w-11 shrink-0 p-0"
              :aria-label="t('globals.messages.back')"
              @click="goBackToList"
            >
              <ChevronLeft class="size-4" />
            </Button>

            <div class="min-w-0 flex-1">
              <div class="flex min-w-0 items-center gap-2">
                <h2
                  class="min-w-0 truncate text-base font-semibold tracking-[-0.02em] text-ink"
                  :title="ticket?.subject"
                >
                  {{ ticket?.subject || t('globals.terms.myTicket', 1) }}
                </h2>
                <span
                  v-if="ticket"
                  :class="[PORTAL_STATUS_PILL_CLASS, portalTicketStatusClass(ticket.status_class)]"
                  :title="portalStatusLabel(t, ticket.status_key || ticket.status_class, ticket.status_label)"
                >
                  {{ portalStatusLabel(t, ticket.status_key || ticket.status_class, ticket.status_label) }}
                </span>
              </div>
              <p v-if="ticket" class="min-w-0 truncate text-xs text-muted-foreground">
                #{{ ticket.reference_number }}
              </p>
            </div>

            <button
              v-if="ticket"
              type="button"
              class="flex h-11 w-11 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:h-8 lg:w-8"
              :aria-label="t('copilot.details')"
              :aria-expanded="detailsOpen"
              @click="toggleSidebar"
            >
              <PanelRightClose
                v-if="detailsOpen"
                :stroke-width="1.5"
                class="size-4"
                aria-hidden="true"
              />
              <PanelRightDashed v-else :stroke-width="1.5" class="size-4" aria-hidden="true" />
            </button>
          </div>

          <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
            <div class="relative min-h-0 flex-1">
              <div
                ref="messagesContainerRef"
                data-testid="portal-messages"
                class="h-full overflow-y-auto px-4 py-4 [overflow-anchor:none]"
                @scroll="handleScroll"
              >
                <div ref="messagesContentRef">
                  <Error v-if="errorMessage" class="mb-4" :errorMessage="errorMessage" :border="true" />

                  <div v-if="loading && !ticket" class="flex justify-center py-10">
                    <Spinner />
                  </div>

                  <template v-else-if="ticket">
                    <div v-if="ticket.page < ticket.total_pages" class="mb-4 flex justify-center">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        :disabled="loadingEarlier"
                        @click="loadEarlier"
                      >
                        <Spinner v-if="loadingEarlier" class="mr-2 size-4" />
                        {{ t('portal.loadEarlierMessages') }}
                      </Button>
                    </div>

                    <div class="space-y-3">
                      <PortalMessageBubble
                        v-for="message in ticket.messages"
                        :key="message.id"
                        :message="message"
                      />
                    </div>
                  </template>
                </div>
              </div>

              <ScrollToBottomButton
                :is-at-bottom="!hasUserScrolled"
                :unread-count="unreadMessages"
                @scroll-to-bottom="handleScrollToBottom"
              />
            </div>

            <PortalReplyBox
              v-if="ticket"
              :number="ticket.reference_number"
              @sent="handleReplySent"
            />
          </div>
        </div>
      </ResizablePanel>

      <ResizableHandle
        v-if="!useDetailsDrawer"
        v-show="sidebarOpen"
        class="w-2 bg-transparent after:w-2 can-hover:hover:after:bg-border"
        :aria-label="t('copilot.details')"
        @dragging="resizingSidebar = $event"
        @keydown.capture="onSidebarResizeKey"
        @keyup="resizingSidebar = false"
        @blur="resizingSidebar = false"
      />

      <ResizablePanel
        v-if="!useDetailsDrawer"
        ref="sidebarPanelRef"
        :order="2"
        size-unit="px"
        :default-size="sidebarOpen ? sidebarWidth : 0"
        :min-size="240"
        :collapsible="true"
        :collapsed-size="0"
        class="min-w-0 overflow-hidden rounded-xl border border-border bg-background data-[state=collapsed]:border-0"
        @collapse="onSidebarCollapse"
        @expand="onSidebarExpand"
      >
        <PortalTicketSidebar v-if="ticket" :ticket="ticket" />
      </ResizablePanel>
    </ResizablePanelGroup>

    <Sheet
      v-if="showContent && useDetailsDrawer"
      :open="sheetSidebarOpen"
      @update:open="sheetSidebarOpen = $event"
    >
      <SheetContent
        side="right"
        class="w-[90vw] max-w-sm overflow-hidden p-0 [&>button]:hidden"
        :aria-describedby="undefined"
      >
        <SheetTitle class="sr-only">{{ t('copilot.details') }}</SheetTitle>
        <PortalTicketSidebar v-if="ticket" :ticket="ticket" />
      </SheetContent>
    </Sheet>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useElementSize, useMediaQuery, useStorage } from '@vueuse/core'
import { ChevronLeft, PanelRightClose, PanelRightDashed } from 'lucide-vue-next'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useIsMobile, useStickyScroll } from '@shared-ui/composables'
import { Button } from '@shared-ui/components/ui/button'
import ScrollToBottomButton from '@shared-ui/components/ScrollToBottomButton'
import { Error } from '@shared-ui/components/ui/error'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { Sheet, SheetContent, SheetTitle } from '@shared-ui/components/ui/sheet'
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle
} from '@shared-ui/components/ui/resizable'
import PortalMessageBubble from '@main/features/portal/PortalMessageBubble.vue'
import PortalReplyBox from '@main/features/portal/PortalReplyBox.vue'
import PortalTicketSidebar from '@main/features/portal/PortalTicketSidebar.vue'
import {
  PORTAL_STATUS_PILL_CLASS,
  portalStatusLabel,
  portalTicketStatusClass
} from '@main/features/portal/statusClass.js'
import { mergePortalTicket } from '@main/features/portal/portalTicketSync.js'
import { usePortalTicketsStore } from '@main/stores/portalTickets'
import { subscribePortalTicket, unsubscribePortalTicket } from '@main/portalWebSocket.js'

const props = defineProps({
  number: { type: String, required: true }
})

const router = useRouter()
const { t } = useI18n()
const isMobile = useIsMobile()
const portalTickets = usePortalTicketsStore()

const detailContainerRef = ref(null)
const { width: panelGroupWidth } = useElementSize(detailContainerRef)
const compactViewport = useMediaQuery('(max-width: 1279px)')
const useDetailsDrawer = computed(
  () => compactViewport.value || (panelGroupWidth.value > 0 && panelGroupWidth.value < 640)
)

const sidebarPanelRef = ref(null)
const sidebarOpen = useStorage('portalTicketSidebarOpen', true)
const sidebarWidth = useStorage('portalTicketSidebarWidth', 280)
const resizingSidebar = ref(false)
const sheetSidebarOpen = ref(false)

const messagesContainerRef = ref(null)
const messagesContentRef = ref(null)

const ticket = ref(null)
const loading = ref(true)
const loadingEarlier = ref(false)
const errorMessage = ref('')
const unreadMessages = ref(0)
let refreshTimer = null
let refreshSeq = 0

const { hasUserScrolled, scrollToBottom, handleScroll } = useStickyScroll(
  messagesContainerRef,
  messagesContentRef,
  {
    skipAutoScroll: () => loadingEarlier.value,
    onArriveBottom: () => {
      unreadMessages.value = 0
    }
  }
)

const showContent = computed(() => ticket.value || loading.value || errorMessage.value)
const detailsOpen = computed(() =>
  useDetailsDrawer.value ? sheetSidebarOpen.value : sidebarOpen.value
)

watch(useDetailsDrawer, () => {
  sheetSidebarOpen.value = false
})

watch(
  () => portalTickets.tickets,
  () => portalTickets.markRead(props.number),
  { deep: true }
)

const clearRefreshTimer = () => {
  if (refreshTimer) {
    clearTimeout(refreshTimer)
    refreshTimer = null
  }
}

const refreshLatest = async () => {
  const seq = ++refreshSeq
  try {
    const response = await api.getPortalTicket(props.number)
    if (seq !== refreshSeq) return
    const data = response?.data?.data
    if (!data) return
    ticket.value = mergePortalTicket(ticket.value, data)
    portalTickets.markRead(props.number)
    errorMessage.value = ''
  } catch (error) {
    if (seq !== refreshSeq) return
    if (error?.response?.status === 404) {
      await portalTickets.refresh()
      router.push({ name: 'portal-tickets' })
    }
  }
}

watch(
  () => portalTickets.ticketRefreshSeq,
  () => {
    if (portalTickets.lastTicketEventKind === 'delete') {
      clearRefreshTimer()
      portalTickets.refresh()
      router.push({ name: 'portal-tickets' })
      return
    }
    clearRefreshTimer()
    refreshTimer = setTimeout(() => {
      refreshTimer = null
      refreshLatest()
    }, 100)
  }
)

const goBackToList = () => {
  router.push({ name: 'portal-tickets' })
}

const toggleSidebar = () => {
  if (useDetailsDrawer.value) {
    sheetSidebarOpen.value = !sheetSidebarOpen.value
    return
  }
  if (sidebarOpen.value) {
    sidebarPanelRef.value?.collapse()
  } else {
    sidebarPanelRef.value?.resize(sidebarWidth.value)
  }
}

const onSidebarCollapse = () => {
  sidebarOpen.value = false
}

const onSidebarExpand = () => {
  sidebarOpen.value = true
}

const onLayoutChange = (sizes) => {
  if (sizes.length === 2 && sizes[1] > 0) {
    if (resizingSidebar.value) {
      sidebarWidth.value = sizes[1]
    } else if (sidebarOpen.value) {
      sidebarPanelRef.value?.resize(sidebarWidth.value)
    }
  }
}

const onSidebarResizeKey = (event) => {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  resizingSidebar.value = true
}

const load = async () => {
  loading.value = true
  errorMessage.value = ''
  try {
    const response = await api.getPortalTicket(props.number)
    ticket.value = response?.data?.data || null
    if (ticket.value) portalTickets.markRead(ticket.value.reference_number)
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    loading.value = false
  }
}

const loadEarlier = async () => {
  const nextPage = (ticket.value?.page || 1) + 1
  if (nextPage > (ticket.value?.total_pages || 1)) return
  loadingEarlier.value = true
  errorMessage.value = ''
  try {
    const response = await api.getPortalTicket(props.number, { page: nextPage })
    const data = response?.data?.data
    if (data?.messages?.length) {
      const seen = new Set((ticket.value.messages || []).map((message) => message.id))
      const earlier = data.messages.filter((message) => !seen.has(message.id))
      ticket.value.messages = [...earlier, ...(ticket.value.messages || [])]
    }
    ticket.value.page = data?.page || nextPage
    ticket.value.total_pages = data?.total_pages || ticket.value.total_pages
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    loadingEarlier.value = false
  }
}

const handleScrollToBottom = () => {
  hasUserScrolled.value = false
  unreadMessages.value = 0
  scrollToBottom()
}

const handleReplySent = async () => {
  hasUserScrolled.value = false
  unreadMessages.value = 0
  await refreshLatest()
  await nextTick()
  scrollToBottom()
  await portalTickets.refresh()
}

watch(
  () => ticket.value?.messages?.at(-1)?.id,
  (messageID, previousMessageID) => {
    if (!messageID || messageID === previousMessageID) return
    const latestMessage = ticket.value?.messages?.at(-1)
    const isOwnMessage = latestMessage?.is_agent === false
    if (isOwnMessage || !hasUserScrolled.value) {
      hasUserScrolled.value = false
      unreadMessages.value = 0
      nextTick(scrollToBottom)
      return
    }
    unreadMessages.value++
  }
)

watch(
  () => props.number,
  (number, oldNumber) => {
    unsubscribePortalTicket(oldNumber)
    clearRefreshTimer()
    refreshSeq++
    ticket.value = null
    hasUserScrolled.value = false
    unreadMessages.value = 0
    subscribePortalTicket(number)
    load()
  }
)

onMounted(() => {
  subscribePortalTicket(props.number)
  load()
  nextTick(() => {
    if (!sidebarOpen.value) sidebarPanelRef.value?.collapse()
  })
})

onBeforeUnmount(() => {
  clearRefreshTimer()
  refreshSeq++
  unsubscribePortalTicket(props.number)
})
</script>
