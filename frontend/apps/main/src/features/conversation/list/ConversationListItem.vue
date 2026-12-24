<template>
  <ContextMenu>
    <ContextMenuTrigger asChild>
      <router-link
        :to="conversationRoute"
        :aria-current="isCurrent ? 'page' : undefined"
        class="group relative grid h-16 cursor-pointer grid-cols-[30px_minmax(0,1fr)_7px] items-start gap-[9px] px-[11px] pt-3 transition-colors duration-140 focus-visible:z-10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
        :class="{
          'bg-primary-soft': isCurrent,
          'bg-primary/5 can-hover:hover:bg-primary/10': isItemSelected && !isCurrent,
          'can-hover:hover:bg-surface-2': !isCurrent && !isItemSelected
        }"
      >
        <span
          v-if="overdueSla"
          class="pointer-events-none absolute inset-y-2 left-0 w-[3px] rounded-r-full bg-destructive"
          aria-hidden="true"
        />
        <div class="relative size-7">
          <div class="transition-opacity" :class="avatarOpacityClass" :aria-hidden="showCheckbox">
            <span
              class="grid size-7 place-items-center rounded-[7px] font-mono text-[12px] font-medium leading-none transition-colors duration-140"
              :class="isCurrent ? 'bg-primary text-primary-foreground' : avatarToneClass"
            >
              {{ avatarInitials }}
            </span>
          </div>
          <div
            v-if="canBulkAct"
            class="absolute inset-0 items-center justify-center"
            :class="showCheckbox ? 'flex' : 'hidden can-hover:group-hover:flex'"
            @click.prevent.stop="handleCheckboxClick"
          >
            <Checkbox
              :checked="isItemSelected"
              :aria-label="t('conversation.bulkActions.selectConversation')"
              class="size-4"
            />
          </div>
        </div>

        <div class="min-w-0">
          <div class="flex min-w-0 items-center justify-between gap-2">
            <p
              class="min-w-0 flex-1 truncate text-[13px] font-semibold leading-5"
              :class="isCurrent ? 'text-primary-hover' : 'text-ink'"
              :title="titleText"
            >
              {{ titleText }}
            </p>
            <span
              class="inline-flex min-h-5 max-w-[96px] shrink-0 items-center justify-center truncate rounded-xl px-[7px] text-[11px] font-semibold leading-5"
              :class="
                isCurrent
                  ? 'bg-primary text-primary-foreground'
                  : hasOwner
                    ? 'bg-surface-3 text-ink-soft'
                    : 'bg-warning-soft text-warning'
              "
              :title="ownerLabel"
            >
              {{ ownerLabel }}
            </span>
          </div>

          <div class="mt-[3px] flex min-w-0 items-center gap-1.5">
            <p
              class="min-w-0 flex-1 truncate text-xs leading-[1.5]"
              :class="isUnread ? 'font-medium text-ink-soft' : 'text-muted-foreground'"
            >
              <template v-if="isTyping">
                <span class="italic text-ink">{{ $t('globals.terms.typing') }}</span>
              </template>
              <template v-else-if="hasDraftForConversation && !isCurrent">
                <span class="font-medium text-ink">{{ $t('globals.terms.draft') }}:</span>
                {{ draftPreview }}
              </template>
              <template v-else>{{ trimmedLastMessage }}</template>
            </p>
            <Tooltip v-if="overdueSla">
              <TooltipTrigger as-child>
                <span
                  tabindex="0"
                  class="inline-flex shrink-0 items-center gap-0.5 rounded-md border border-destructive/25 bg-destructive/10 px-1.5 py-0.5 text-[11px] font-semibold leading-none text-destructive tabular-nums focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                  :aria-label="overdueAriaLabel"
                  @keydown.enter.prevent.stop
                  @keydown.space.prevent.stop
                >
                  <AlertCircle class="size-3 shrink-0" :stroke-width="2" aria-hidden="true" />
                  <span class="whitespace-nowrap">{{ t('sla.overdueBy') }} {{ overdueSla.sla.value }}</span>
                </span>
              </TooltipTrigger>
              <TooltipContent side="top" class="max-w-[16rem]">
                <div v-for="deadline in overdueSlaDeadlines" :key="deadline.key" class="py-1">
                  <p class="font-medium">{{ t(deadline.title) }}</p>
                  <p class="text-muted-foreground">
                    {{ t('sla.overdueBy') }} {{ deadline.sla.value }} · {{ formatFullTimestamp(deadline.dueAt, locale) }}
                  </p>
                </div>
              </TooltipContent>
            </Tooltip>
            <span
              v-if="isUnread"
              class="inline-flex min-w-4 shrink-0 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-semibold leading-4 text-primary-foreground"
            >
              {{ conversation.unread_message_count > 9 ? '9+' : conversation.unread_message_count }}
            </span>
          </div>
        </div>

        <span
          class="mt-[9px] size-[7px] rounded-full"
          :class="isUnread ? 'bg-primary' : 'bg-border-strong'"
          aria-hidden="true"
        />
      </router-link>
    </ContextMenuTrigger>
    <ContextMenuContent>
      <!-- Long press is the only way to reach the first checkbox on touch. -->
      <ContextMenuItem v-if="canBulkAct && !showCheckbox" @click="handleSelect">
        <SquareCheck class="w-4 h-4 mr-2" />
        {{ $t('conversation.bulkActions.selectConversation') }}
      </ContextMenuItem>
      <ContextMenuItem @click="handleMarkAsUnread">
        <MailOpen class="w-4 h-4 mr-2" />
        {{ $t('globals.messages.markAsUnread') }}
      </ContextMenuItem>
    </ContextMenuContent>
  </ContextMenu>
</template>

<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { AlertCircle, MailOpen, SquareCheck } from 'lucide-vue-next'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger
} from '@shared-ui/components/ui/context-menu'
import { Checkbox } from '@shared-ui/components/ui/checkbox'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { useConversationStore } from '@main/stores/conversation'
import { useUsersStore } from '@main/stores/users'
import { useTeamStore } from '@main/stores/team'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { useBulkActionPermissions } from '@/composables/useBulkActionPermissions'
import { useI18n } from 'vue-i18n'
import { formatPersonName, formatPersonInitials } from '@shared-ui/utils/string'
import { formatFullTimestamp } from '@shared-ui/utils/datetime.js'
import { getOverdueSlaDeadlines } from '@main/utils/overdueSla'

const route = useRoute()
const conversationStore = useConversationStore()
const usersStore = useUsersStore()
const teamStore = useTeamStore()
const appSettingsStore = useAppSettingsStore()
const { canBulkAct } = useBulkActionPermissions()
const { t, locale } = useI18n()

const props = defineProps({
  conversation: Object,
  currentConversation: Object,
  contactFullName: String,
  now: { type: Number, required: true }
})

const handleMarkAsUnread = () => {
  conversationStore.markAsUnread(props.conversation.uuid)
}

const conversationRoute = computed(() => {
  if (String(route.name).startsWith('livechat')) {
    return {
      name: 'livechat-conversation',
      params: { uuid: props.conversation.uuid },
      query: props.conversation.mentioned_message_uuid
        ? { scrollTo: props.conversation.mentioned_message_uuid }
        : {}
    }
  }
  const baseRoute = route.params.teamID
    ? 'team-inbox-conversation'
    : route.params.viewID
      ? 'view-inbox-conversation'
      : 'inbox-conversation'
  return {
    name: baseRoute,
    params: {
      uuid: props.conversation.uuid,
      ...(baseRoute === 'team-inbox-conversation' && { teamID: route.params.teamID }),
      ...(baseRoute === 'view-inbox-conversation' && { viewID: route.params.viewID })
    },
    query: props.conversation.mentioned_message_uuid
      ? { scrollTo: props.conversation.mentioned_message_uuid }
      : {}
  }
})

watch(
  () => props.conversation.uuid,
  (uuid) => {
    if (uuid) conversationStore.hydrateCustomerMessage(props.conversation)
  },
  { immediate: true }
)

const conversationStatus = computed(() =>
  conversationStore.statuses.find((status) => status.name === props.conversation.status))

const overdueSlaDeadlines = computed(() =>
  getOverdueSlaDeadlines(props.conversation, conversationStatus.value?.category, props.now))

const overdueSla = computed(() => overdueSlaDeadlines.value[0])
const overdueAriaLabel = computed(() =>
  overdueSla.value
    ? `${t(overdueSla.value.title)}: ${t('sla.overdueBy')} ${overdueSla.value.sla.value}`
    : '')

const trimmedLastMessage = computed(() => {
  const message = String(props.conversation.customer_message || '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
    .join(' ')
  return message.length > 120 ? message.slice(0, 120) + '...' : message
})

const assignedAgent = computed(() => usersStore.users.find((agent) =>
  String(agent.id) === String(props.conversation.assigned_user_id)))
const assignedTeam = computed(() => teamStore.teams.find((team) =>
  String(team.id) === String(props.conversation.assigned_team_id)))
const hasOwner = computed(() => !!(props.conversation.assigned_user_id || props.conversation.assigned_team_id))
const ownerLabel = computed(() => {
  if (assignedAgent.value) {
    return formatPersonName(assignedAgent.value)
  }
  if (props.conversation.assigned_user_id) return t('globals.terms.assignee')
  if (props.conversation.assigned_team_id) return assignedTeam.value?.name || t('globals.terms.team', 1)
  return t('globals.terms.unassigned')
})

const hasDraftForConversation = computed(() => {
  return conversationStore.conversationHasDraft(props.conversation.uuid)
})

const isTyping = computed(() => conversationStore.typingByUUID[props.conversation.uuid] === true)

const draftPreview = computed(() => {
  const draft = conversationStore.conversationDraftPreview(props.conversation.uuid)
  if (!draft?.content && !draft?.meta?.attachments?.length) return ''
  const text = (draft.content || '').replace(/<[^>]*>/g, '').trim()
  if (text) return text.length > 120 ? text.slice(0, 120) + '...' : text
  if (draft.meta?.attachments?.length) return conversationStore.getMediaPreview(draft.meta.attachments)
  if (/<img\b/i.test(draft.content || '')) return t('globals.terms.image', 1)
  return ''
})

const showSubject = computed(
  () => appSettingsStore.settings['app.show_conversation_subject'] !== false
)

const titleText = computed(() =>
  showSubject.value && props.conversation.subject
    ? props.conversation.subject
    : props.contactFullName
)

const isUnread = computed(() => props.conversation.unread_message_count > 0)

const isCurrent = computed(() => props.conversation.uuid === props.currentConversation?.uuid)

const isItemSelected = computed(() => {
  return conversationStore.isSelected(props.conversation.uuid)
})

const showCheckbox = computed(() => {
  if (!canBulkAct.value) return false
  return isItemSelected.value || conversationStore.selectedCount > 0
})

const avatarOpacityClass = computed(() => {
  if (showCheckbox.value) return 'opacity-0'
  if (canBulkAct.value) return 'opacity-100 can-hover:group-hover:opacity-0'
  return 'opacity-100'
})

const avatarInitials = computed(() => {
  const contact = props.conversation.contact || {}
  const initials = formatPersonInitials(contact)
  return (initials || (props.contactFullName || '').trim().slice(0, 2)).toUpperCase()
})

const avatarToneClass = computed(() => {
  const key = String(props.conversation.contact?.id ?? props.conversation.uuid ?? '')
  let hash = 0
  for (let i = 0; i < key.length; i += 1) {
    hash = (hash * 31 + key.charCodeAt(i)) % 997
  }
  return [
    'bg-surface-3 text-ink-soft',
    'bg-accent-soft text-accent-ink',
    'bg-warning-soft text-warning',
    'bg-primary-soft text-primary'
  ][hash % 4]
})

const handleCheckboxClick = (event) => {
  conversationStore.toggleSelect(props.conversation.uuid, event.shiftKey)
}

const handleSelect = () => {
  conversationStore.toggleSelect(props.conversation.uuid, false)
}
</script>
