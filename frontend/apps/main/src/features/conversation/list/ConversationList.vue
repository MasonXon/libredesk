<template>
  <div class="flex h-full min-h-0 flex-col">
    <!-- Bulk Action Toolbar (when items selected) -->
    <ConversationBulkActionToolbar v-if="hasSelection && canBulkAct" />

    <template v-else>
      <!-- Inbox type filters -->
      <div
        class="flex shrink-0 items-center gap-[5px] border-b border-border px-[9px] py-[7px]"
        :class="hasChips ? 'min-h-[46px]' : 'min-h-[38px]'"
      >
        <div v-if="isLivechatList" class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
          <button
            v-for="chip in livechatChips"
            :key="chip.key"
            type="button"
            :class="[CHIP_CLASS, chip.key === livechatChip ? CHIP_ACTIVE_CLASS : CHIP_IDLE_CLASS]"
            :aria-pressed="chip.key === livechatChip"
            @click="selectLivechatChip(chip)"
          >
            {{ chip.label }}
          </button>
        </div>
        <div v-else-if="showsInboxChips" class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
          <button
            v-for="chip in inboxChips"
            :key="chip.type"
            type="button"
            :class="[CHIP_CLASS, chip.type === route.params.type ? CHIP_ACTIVE_CLASS : CHIP_IDLE_CLASS]"
            :aria-pressed="chip.type === route.params.type"
            @click="navigateToInboxWithSwipe(chip.type)"
          >
            {{ chip.label }}
          </button>
        </div>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              class="grid size-[26px] shrink-0 place-items-center rounded-md text-muted-foreground transition-colors duration-140 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              :class="{ 'ml-auto': !hasChips }"
              :aria-label="t('globals.terms.filter')"
              :title="t('globals.terms.filter')"
            >
              <svg
                class="size-[18px] shrink-0"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.8"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M4 5h16l-6 7v6l-4 2v-8z" />
              </svg>
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuRadioGroup
              :model-value="conversationStore.getListStatus"
              @update:model-value="handleStatusChange"
            >
              <DropdownMenuRadioItem
                v-for="status in conversationStore.statusOptions"
                :key="status.label"
                :value="status.label"
              >
                {{ status.label }}
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
            <div class="my-1 h-px bg-border" />
            <DropdownMenuRadioGroup
              :model-value="conversationStore.conversations.sortField"
              @update:model-value="handleSortChange"
            >
              <DropdownMenuRadioItem
                v-for="option in SORT_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ t(option.labelKey) }}
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </template>

    <!-- Content -->
    <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
      <EmptyList
        v-if="showEmpty"
        key="empty"
        class="px-4 py-8"
        :title="t('conversation.noConversationsFound')"
        :message="t('conversation.tryAdjustingFilters')"
        :icon="Inbox"
      />

      <EmptyList
        v-if="hasErrored"
        key="error"
        class="px-4 py-8"
        :title="t('conversation.couldNotFetch')"
        :message="conversationStore.conversations.errorMessage"
        :icon="MessageCircleWarning"
      />

      <div
        v-if="!hasErrored && !conversationStore.conversations.loading"
        class="conv-list divide-y divide-border"
        :class="[{ 'border-b border-border': hasConversations }, chipSwipeClass]"
      >
        <ConversationListItem
          v-for="conversation in conversationStore.conversationsList"
          :key="conversation.uuid"
          :conversation="conversation"
          :currentConversation="conversationStore.current"
          :contactFullName="conversationStore.getContactFullName(conversation.uuid)"
          :now="slaNow"
          class="transition-colors duration-[140ms]"
        />
      </div>

      <div v-if="conversationStore.conversations.loading" class="conv-list divide-y divide-border" :class="chipSwipeClass">
        <ConversationListItemSkeleton v-for="i in 12" :key="i" :index="i - 1" />
      </div>

      <!-- Load More -->
      <div
        v-if="!hasErrored && (conversationStore.conversations.hasMore || hasConversations)"
        class="flex justify-center items-center p-5"
      >
        <Button
          v-if="conversationStore.conversations.hasMore"
          type="button"
          variant="ghost"
          size="sm"
          @click="conversationStore.fetchNextConversations"
          :disabled="conversationStore.conversations.fetching"
          :aria-busy="conversationStore.conversations.fetching || undefined"
          class="text-muted-foreground max-md:h-11 [&_svg]:size-3.5"
        >
          <Loader2
            v-if="conversationStore.conversations.fetching"
            class="animate-spin"
            aria-hidden="true"
          />
          {{
            conversationStore.conversations.fetching
              ? t('globals.terms.loading')
              : t('globals.terms.loadMore')
          }}
        </Button>
        <p
          class="text-sm text-muted-foreground"
          v-else-if="conversationStore.conversationsList.length > 10"
        >
          {{ $t('conversation.allLoaded') }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup>
const SORT_OPTIONS = [
  { value: 'oldest', labelKey: 'conversation.sort.oldestActivity' },
  { value: 'newest', labelKey: 'conversation.sort.newestActivity' },
  { value: 'started_first', labelKey: 'conversation.sort.startedFirst' },
  { value: 'started_last', labelKey: 'conversation.sort.startedLast' },
  { value: 'waiting_longest', labelKey: 'conversation.sort.waitingLongest' },
  { value: 'next_sla_target', labelKey: 'conversation.sort.nextSLATarget' },
  { value: 'priority_first', labelKey: 'conversation.sort.priorityFirst' }
]

import { computed, onMounted, onUnmounted, ref, watch, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Inbox, MessageCircleWarning, Loader2 } from 'lucide-vue-next'
import { Button } from '@shared-ui/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger
} from '@shared-ui/components/ui/dropdown-menu'
import { useConversationStore } from '@/stores/conversation'
import { useUserStore } from '@main/stores/user'
import { permissions as perms } from '@main/constants/permissions'
import { CONVERSATION_LIST_TYPE } from '@/constants/conversation'
import { useTeamStore } from '@/stores/team'
import { useBulkActionPermissions } from '@/composables/useBulkActionPermissions'
import { useInboxNavigation } from '@/composables/useInboxNavigation'
import EmptyList from '@/features/conversation/list/ConversationEmptyList.vue'
import ConversationBulkActionToolbar from '@/features/conversation/list/ConversationBulkActionToolbar.vue'
import ConversationListItem from '@/features/conversation/list/ConversationListItem.vue'
import ConversationListItemSkeleton from '@/features/conversation/list/ConversationListItemSkeleton.vue'

const conversationStore = useConversationStore()
const teamStore = useTeamStore()
const userStore = useUserStore()
const slaNow = ref(Date.now())
let slaTimer = null
onMounted(() => {
  slaTimer = window.setInterval(() => {
    slaNow.value = Date.now()
  }, 30000)
})
onUnmounted(() => {
  window.clearInterval(slaTimer)
})
const { canBulkAct } = useBulkActionPermissions()
const route = useRoute()
const { t } = useI18n()
const { navigateToInbox } = useInboxNavigation()

const swipeDirection = ref(null)
let swipeTimer

const chipSwipeClass = computed(() =>
  swipeDirection.value ? `chip-swipe-${swipeDirection.value}` : ''
)

const navigateToInboxWithSwipe = async (type) => {
  const order = ['assigned', 'mentioned', 'unassigned', 'all']
  // Custom views have no inbox type, so there is no direction to animate from.
  const currentIndex = order.indexOf(route.params.type)
  if (currentIndex === -1) {
    swipeDirection.value = null
  } else {
    swipeDirection.value = order.indexOf(type) > currentIndex ? 'right' : 'left'
  }
  clearTimeout(swipeTimer)
  await navigateToInbox(type)
  await nextTick()
  swipeTimer = setTimeout(() => {
    swipeDirection.value = null
  }, 1500)
}

watch(
  () => conversationStore.conversationsList
    .filter((conversation) => !conversation.assigned_user_id)
    .map((conversation) => conversation.assigned_team_id),
  teamStore.ensureTeamIDs,
  { immediate: true }
)

const hasSelection = computed(() => conversationStore.selectedCount > 0)

// Custom views use the same list header so the inbox filters stay reachable.
const showsInboxChips = computed(() =>
  ['inbox', 'inbox-conversation', 'view-inbox', 'view-inbox-conversation'].includes(route.name)
)
const inboxChips = computed(() => [
  { type: 'assigned', label: t('conversation.myInbox') },
  { type: 'mentioned', label: t('conversation.mentions') },
  // Unassigned conversations are hidden from agents who cannot read them.
  ...(userStore.can(perms.CONVERSATIONS_READ_UNASSIGNED)
    ? [{ type: 'unassigned', label: t('globals.terms.unassigned') }]
    : []),
  // The all-conversations list needs read-all; the API rejects it for everyone else.
  ...(userStore.can(perms.CONVERSATIONS_READ_ALL)
    ? [{ type: 'all', label: t('globals.messages.all') }]
    : [])
])

const CHIP_CLASS =
  'inline-flex shrink-0 items-center rounded-full border px-2.5 py-1 text-xs font-semibold transition-colors'
const CHIP_ACTIVE_CLASS = 'border-primary-border bg-primary-soft text-primary-hover'
const CHIP_IDLE_CLASS =
  'border-transparent text-muted-foreground can-hover:hover:bg-surface-2 can-hover:hover:text-ink'

const isLivechatList = computed(() => String(route.name).startsWith('livechat'))
const hasChips = computed(() => showsInboxChips.value || isLivechatList.value)

const livechatChip = ref('all')

// Snoozed chats are paused, not finished, so ongoing covers both open categories.
const statusFilter = (categories) => {
  const rules = conversationStore.statuses
    .filter((status) => categories.includes(status.category))
    .map((status) => ({
      model: 'conversation_statuses',
      field: 'name',
      operator: 'equals',
      value: status.name
    }))
  return rules.length > 1 ? [{ logic: 'OR', rules }] : rules
}

const livechatChips = computed(() => [
  { key: 'all', label: t('globals.messages.all'), filters: [] },
  {
    key: 'ongoing',
    label: t('conversation.filter.ongoing'),
    filters: statusFilter(['open', 'waiting'])
  },
  { key: 'ended', label: t('conversation.filter.ended'), filters: statusFilter(['resolved']) }
])

const selectLivechatChip = (chip) => {
  if (livechatChip.value === chip.key) return
  livechatChip.value = chip.key
  conversationStore.setListStatus('', false)
  conversationStore.resetConversations()
  conversationStore.fetchConversationsList(true, CONVERSATION_LIST_TYPE.LIVECHAT, 0, chip.filters)
}

const handleStatusChange = (status) => {
  conversationStore.setListStatus(status)
}

const handleSortChange = (order) => {
  conversationStore.setListSortField(order)
}

const hasConversations = computed(() => conversationStore.conversationsList.length !== 0)
const hasErrored = computed(() => !!conversationStore.conversations.errorMessage)
const showEmpty = computed(
  () =>
    !hasConversations.value &&
    !hasErrored.value &&
    !conversationStore.conversations.loading &&
    !conversationStore.conversations.fetching
)
</script>

<style scoped>
.conv-list {
  min-height: 0;
}

.conv-list.chip-swipe-left .conv-item,
.conv-list.chip-swipe-left > :deep(.conv-item),
.chip-swipe-left > * {
  animation: chip-swipe-left 180ms ease-out both;
}

.chip-swipe-right > * {
  animation: chip-swipe-right 180ms ease-out both;
}

@keyframes chip-swipe-left {
  from { transform: translateX(16px); opacity: .45; }
  to { transform: translateX(0); opacity: 1; }
}

@keyframes chip-swipe-right {
  from { transform: translateX(-16px); opacity: .45; }
  to { transform: translateX(0); opacity: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .chip-swipe-left > *,
  .chip-swipe-right > * {
    animation: none;
  }
}
</style>
