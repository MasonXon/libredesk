<template>
  <div v-if="!isSearchRoute" class="flex h-full min-h-0 flex-col">
    <PageTitleBar
      :title="title"
      :stats="stats"
      :action-label="actionLabel"
      :action-icon="actionIcon"
      @action="openCreateConversation"
    />

    <ResizablePanelGroup
      direction="horizontal"
      class="min-h-0 w-full flex-1 px-2.5 pb-2.5"
      @layout="onLayoutChange"
    >
      <!-- Conversation List Panel -->
      <ResizablePanel
        v-if="!isMobile"
        :order="1"
        size-unit="px"
        :default-size="panelSizes[0]"
        :min-size="240"
        :max-size="560"
        class="min-w-0 overflow-hidden rounded-xl border border-border bg-background"
      >
        <ConversationList />
      </ResizablePanel>

      <ResizableHandle
        v-if="!isMobile"
        class="w-2 bg-transparent after:w-2 can-hover:hover:after:bg-border"
        :aria-label="$t('globals.terms.conversation', 2)"
      />

      <!-- v-show, not v-if: the list keeps its scroll position. -->
      <ConversationList
        v-if="isMobile"
        v-show="isListRoute"
        class="h-full w-full overflow-hidden rounded-xl border border-border bg-background"
      />

      <!-- Conversation Detail Panel -->
      <ResizablePanel
        v-show="!isMobile || !isListRoute"
        :order="2"
        :min-size="isMobile ? 100 : 30"
        class="min-w-0"
      >
        <router-view v-slot="{ Component }">
          <keep-alive :max="1">
            <component :is="Component" :key="listFamilyKey" />
          </keep-alive>
        </router-view>
      </ResizablePanel>
    </ResizablePanelGroup>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import { Plus } from 'lucide-vue-next'
import ConversationList from '@/features/conversation/list/ConversationList.vue'
import PageTitleBar from '@/components/layout/PageTitleBar.vue'
import { useConversationStore } from '@/stores/conversation'
import { useUserStore } from '@main/stores/user'
import { permissions as perms } from '@main/constants/permissions'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents'
import { useIsMobile } from '@shared-ui/composables'
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle
} from '@shared-ui/components/ui/resizable'

defineOptions({ name: 'InboxLayout' })

const route = useRoute()
const { t } = useI18n()
const isMobile = useIsMobile()
const conversationStore = useConversationStore()
const userStore = useUserStore()
const emitter = useEmitter()
const isSearchRoute = computed(() => route.name === 'search')
// Every detail route is its list route's name plus `-conversation`.
const isListRoute = computed(() => !String(route.name).endsWith('-conversation'))
const listRouteName = computed(() => String(route.name).replace(/-conversation$/, ''))

// Keep list state within an inbox family, but rebuild after switching families so each view refetches.
const listFamilyVisits = ref(0)
const listFamilyKey = ref(listRouteName.value)
watch(listRouteName, (name, previous) => {
  if (name === previous) return
  listFamilyVisits.value += 1
  listFamilyKey.value = `${name}:${listFamilyVisits.value}`
})

// [conversationList, conversationDetail]
const panelSizes = useStorage('inboxPanelSizesPx', [345, 0])

const isTypeInbox = computed(() => ['inbox', 'inbox-conversation'].includes(route.name))
const isLivechat = computed(() => String(route.name).startsWith('livechat'))

const title = computed(() =>
  isLivechat.value ? t('globals.terms.liveChat') : t('globals.terms.inbox')
)
const isTeamOrViewInbox = computed(() =>
  ['team-inbox', 'team-inbox-conversation', 'view-inbox', 'view-inbox-conversation'].includes(
    route.name
  )
)

const stats = computed(() => {
  if (isTypeInbox.value) {
    return [
      { label: t('conversation.myInbox'), value: conversationStore.sidebarCounts.assigned },
      { label: t('conversation.mentions'), value: conversationStore.sidebarCounts.mentioned },
      { label: t('globals.terms.unassigned'), value: conversationStore.sidebarCounts.unassigned },
      // The all-conversations list needs read-all; other roles cannot open it.
      ...(userStore.can(perms.CONVERSATIONS_READ_ALL)
        ? [{ label: t('globals.messages.all'), value: conversationStore.sidebarCounts.all }]
        : [])
    ]
  }
  if (isLivechat.value) {
    return [{ label: t('globals.terms.active'), value: conversationStore.conversations.total }]
  }
  if (isTeamOrViewInbox.value) {
    const total = conversationStore.conversations.total
    return [{ label: t('globals.terms.conversation', total), value: total }]
  }
  return []
})

const actionLabel = computed(() => {
  if (isTypeInbox.value) return t('conversation.newConversation')
  if (isLivechat.value) return t('globals.terms.startChat')
  return ''
})
const actionIcon = computed(() => (actionLabel.value ? Plus : null))

const openCreateConversation = () => {
  emitter.emit(EMITTER_EVENTS.OPEN_CREATE_CONVERSATION)
}

const onLayoutChange = (sizes) => {
  if (sizes.length === 2) panelSizes.value = sizes
}
</script>
