<template>
  <Tabs v-model="activeTab" class="flex h-full min-h-0 flex-col" @keydown.capture="copilotPointerOpened = false">
    <div class="flex min-h-[46px] shrink-0 items-center gap-[5px] border-b border-border px-[9px] py-[7px]">
      <TabsList class="h-auto w-full justify-start gap-[5px] rounded-none bg-transparent p-0">
        <TabsTrigger value="details" :class="sidebarTabClass('details')">{{ $t('copilot.details') }}</TabsTrigger>
        <TabsTrigger value="copilot" :class="sidebarTabClass('copilot')" @pointerdown="copilotPointerOpened = activeTab !== 'copilot'">{{ COPILOT_NAME }}</TabsTrigger>
      </TabsList>
    </div>

    <TabsContent value="details" class="mt-0 min-h-0 flex-1 overflow-y-auto overscroll-contain">
      <ConversationSideBarContact />

      <SidebarGroup :title="$t('globals.terms.conversation', 2)">
        <template #action>
          <Tooltip v-if="canClassify">
            <TooltipTrigger as-child>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                class="h-7 w-7 shrink-0 text-muted-foreground hover:text-foreground"
                :aria-label="t('actions.aiClassify')"
                :disabled="isClassifying"
                @click="classifyConversation"
              >
                <Loader2 v-if="isClassifying" class="h-4 w-4 animate-spin" aria-hidden="true" />
                <Sparkles v-else class="h-4 w-4" aria-hidden="true" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{{ t('actions.aiClassify') }}</TooltipContent>
          </Tooltip>
        </template>
        <div class="grid gap-[7px]">
          <DropdownMenu v-if="conversationStore.current?.status">
            <DropdownMenuTrigger :class="KV_ROW_CLASS">
              <span class="shrink-0 text-muted-foreground">{{ t('globals.terms.status') }}</span>
              <span class="flex min-w-0 items-center gap-1.5 font-semibold">
                <span class="truncate">{{ localizeStatus(t, conversationStore.current.status) }}</span>
                <ChevronDown class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
              </span>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem
                v-for="status in conversationStore.statusOptions"
                :key="status.value"
                @click="handleUpdateStatus(status.label)"
              >
                {{ localizeStatus(t, status.label) }}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>

          <SelectAgentCombobox
            v-model="conversationStore.current.assigned_user_id"
            include-none
            current-user-first
            block-away-reassigning
            @select="selectAgent"
          >
            <template #trigger="{ selected }">
              <button type="button" :class="KV_ROW_CLASS">
                <span class="shrink-0 text-muted-foreground">{{ t('globals.terms.assignee') }}</span>
                <span class="flex min-w-0 items-center gap-1 font-semibold">
                  <span class="truncate">{{ selected?.label || t('globals.terms.unassigned') }}</span>
                  <ChevronsUpDown class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                </span>
              </button>
            </template>
          </SelectAgentCombobox>

          <SelectTeamCombobox
            :model-value="conversationStore.current.assigned_team_id"
            include-none
            @select="selectTeam"
          >
            <template #trigger="{ selected }">
              <button type="button" :class="KV_ROW_CLASS">
                <span class="shrink-0 text-muted-foreground">{{ t('globals.terms.team') }}</span>
                <span class="flex min-w-0 items-center gap-1 font-semibold">
                  <span class="truncate">{{ selected?.label || t('globals.terms.none') }}</span>
                  <ChevronsUpDown class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                </span>
              </button>
            </template>
          </SelectTeamCombobox>

          <div class="flex items-center gap-1">
            <SelectComboBox
              v-model="conversationStore.current.priority_id"
              :items="priorityOptions"
              :placeholder="t('placeholders.selectPriority')"
              type="priority"
              @select="selectPriority"
            >
              <template #trigger="{ selected }">
                <button type="button" :class="[KV_ROW_CLASS, 'min-w-0 flex-1']">
                  <span class="shrink-0 text-muted-foreground">{{ t('globals.terms.priority') }}</span>
                  <span class="flex min-w-0 items-center gap-1 font-semibold">
                    <span class="truncate">{{
                      selected?.label ? localizePriority(t, selected.label) : t('globals.terms.none')
                    }}</span>
                    <ChevronsUpDown class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                  </span>
                </button>
              </template>
            </SelectComboBox>
            <Tooltip v-if="canUpdatePriority && priorityOptions.length">
              <TooltipTrigger as-child>
                <button
                  type="button"
                  class="flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground/60 transition-colors hover:text-ink focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                  :class="{ 'cursor-not-allowed opacity-40': !nextPriority || isPromoting }"
                  :aria-disabled="!nextPriority || isPromoting"
                  :aria-label="promoteLabel"
                  @click="promotePriority"
                >
                  <Loader2 v-if="isPromoting" class="size-3 animate-spin" aria-hidden="true" />
                  <ArrowUp v-else class="size-3" :stroke-width="2" aria-hidden="true" />
                </button>
              </TooltipTrigger>
              <TooltipContent>{{ promoteLabel }}</TooltipContent>
            </Tooltip>
          </div>

          <div class="flex justify-between gap-3 text-[13px]">
            <span class="shrink-0 text-muted-foreground">{{ t('globals.terms.channel') }}</span>
            <span class="min-w-0 text-right font-semibold">
              {{ conversationStore.current?.inbox_name || conversationStore.current?.inbox_channel }}
            </span>
          </div>
        </div>
      </SidebarGroup>

      <SidebarGroup v-if="conversationStore.current" :title="t('conversation.sidebar.responseTarget')">
        <div class="grid gap-[7px]">
          <div class="flex items-center justify-between gap-3 text-[13px]">
            <span class="shrink-0 text-muted-foreground">{{ t('globals.terms.initiatedAt') }}</span>
            <span class="min-w-0 truncate font-semibold">{{ initiatedAt }}</span>
          </div>
          <div
            v-for="target in slaTargets"
            :key="target.key"
            class="flex items-center justify-between gap-3 text-[13px]"
          >
            <span class="shrink-0 text-muted-foreground">{{ target.label }}</span>
            <span class="flex min-w-0 items-center justify-end gap-1.5">
              <SlaBadge
                compact
                :due-at="target.dueAt"
                :actual-at="target.actualAt"
                :key="`${target.key}-${target.dueAt}-${target.actualAt}`"
              />
              <span class="truncate font-semibold">{{ target.time }}</span>
            </span>
          </div>
        </div>

        <div v-if="firstReplyProgress" class="mt-3">
          <div class="flex items-center justify-between gap-3 text-[13px] text-muted-foreground">
            <span>{{ t('conversation.sidebar.firstResponse') }}</span>
            <span>{{ t('conversation.sidebar.slaTarget', { value: firstReplyProgress.total }) }}</span>
          </div>
          <div class="mt-[7px] h-1.5 overflow-hidden rounded-full bg-surface-3">
            <div
              class="h-full rounded-full transition-[width] duration-500"
              :class="firstReplyProgress.tone"
              :style="{ width: `${firstReplyProgress.percent}%` }"
            />
          </div>
          <p class="mt-1.5 text-[13px] text-muted-foreground">{{ firstReplyProgress.note }}</p>
        </div>
      </SidebarGroup>

      <SidebarGroup :title="$t('globals.terms.tag', 2)">
        <div v-if="conversationStore.current">
          <SelectTagCombobox
            multiple
            compact
            keep-open-on-select
            :model-value="conversationStore.current.tags || []"
            @update:modelValue="onTagsChange"
          />
          <div v-if="tagSuggestions.length" class="mt-2 flex flex-wrap items-center gap-1">
            <Button
              v-for="suggestion in tagSuggestions"
              :key="suggestion"
              type="button"
              variant="secondary"
              size="xs"
              class="max-w-full gap-1 px-2 text-xs"
              @click="applySuggestedTag(suggestion)"
            >
              <Plus class="h-3 w-3" aria-hidden="true" />
              <span class="truncate">{{ suggestion }}</span>
            </Button>
          </div>
        </div>
      </SidebarGroup>

      <ContextLinks />

      <SidebarGroup :title="t('conversation.sidebar.information')">
        <ConversationInfo />
      </SidebarGroup>

      <SidebarGroup
        v-if="customAttributeStore.contactAttributeOptions.length > 0"
        :title="t('conversation.sidebar.contactAttributes')"
      >
        <CustomAttributes
          :loading="conversationStore.current.loading"
          :attributes="customAttributeStore.contactAttributeOptions"
          :customAttributes="conversationStore.current?.contact?.custom_attributes || {}"
          @update:setattributes="updateContactCustomAttributes"
        />
      </SidebarGroup>

      <SidebarGroup
        v-if="conversationStore.current?.inbox_channel === 'livechat'"
        :title="t('conversation.sidebar.lastVisitedPages')"
      >
        <ConversationSideBarPageVisits />
      </SidebarGroup>

      <SidebarGroup :title="t('conversation.sidebar.previousConvo')">
        <template #action>
          <div v-if="historySearchOpen" class="relative min-w-0 flex-1">
            <Search
              class="pointer-events-none absolute left-1.5 top-1/2 size-3 -translate-y-1/2 text-muted-foreground"
              aria-hidden="true"
            />
            <Input
              ref="historySearchInput"
              v-model="historySearchTerm"
              :placeholder="t('conversation.search')"
              class="h-6 pl-6 pr-6 text-[13px]"
              @keydown.esc="closeHistorySearch"
            />
            <button
              type="button"
              class="absolute right-1 top-1/2 flex size-4 -translate-y-1/2 items-center justify-center rounded text-muted-foreground hover:text-foreground"
              :aria-label="t('globals.messages.close')"
              @click="closeHistorySearch"
            >
              <X class="size-3" aria-hidden="true" />
            </button>
          </div>
          <Button
            v-else-if="(conversationStore.current?.previous_conversations?.length || 0) > 0"
            type="button"
            variant="ghost"
            size="icon"
            class="h-6 w-6 text-muted-foreground hover:text-foreground"
            :aria-label="t('conversation.search')"
            @click="openHistorySearch"
          >
            <Search class="size-3.5" aria-hidden="true" />
          </Button>
        </template>
        <PreviousConversations :search-term="historySearchTerm" />
      </SidebarGroup>

      <SidebarGroup
        v-if="conversationStore.current?.contact?.id && canReadNotes"
        :title="$t('globals.terms.note', 2)"
      >
        <template #action>
          <Button
            v-if="notesPanel?.canAddNote"
            type="button"
            variant="ghost"
            size="icon"
            class="h-6 w-6 text-muted-foreground hover:text-foreground"
            :aria-label="t('contact.newNote')"
            @click="notesPanel.startAddingNote()"
          >
            <Plus class="size-3.5" aria-hidden="true" />
          </Button>
        </template>
        <ContactNotes ref="notesPanel" :contact-id="conversationStore.current.contact.id" compact />
      </SidebarGroup>
    </TabsContent>

    <TabsContent value="copilot" class="flex-1 min-h-0 mt-0" :class="{ 'copilot-entry': copilotPointerOpened }">
      <CopilotPanel />
    </TabsContent>
  </Tabs>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { Search, X, Sparkles, Loader2, Plus, ChevronsUpDown, ChevronDown, ArrowUp } from 'lucide-vue-next'
import { Button } from '@shared-ui/components/ui/button'
import { Input } from '@shared-ui/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@shared-ui/components/ui/dropdown-menu'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { useConversationStore } from '@/stores/conversation'
import { useUserStore } from '@/stores/user'
import { useAIAssistantStore } from '@/stores/aiAssistant'
import { COPILOT_NAME } from '@/constants/copilot'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@shared-ui/components/ui/tabs'
import ConversationInfo from './ConversationInfo.vue'
import ConversationSideBarContact from '@/features/conversation/sidebar/ConversationSideBarContact.vue'
import ContextLinks from '@/features/conversation/sidebar/ContextLinks.vue'
import CopilotPanel from '@/features/conversation/sidebar/CopilotPanel.vue'
import SidebarGroup from '@/features/conversation/sidebar/SidebarGroup.vue'
import SlaBadge from '@/features/sla/SlaBadge.vue'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { formatMessageTimestamp } from '@shared-ui/utils/datetime.js'
import { localizeStatus, localizePriority } from '@main/utils/conversationLabels'
import { EMITTER_EVENTS, CONVERSATION_ACTIONS } from '@/constants/emitterEvents.js'
import { useEmitter } from '@/composables/useEmitter'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import CustomAttributes from '@/features/conversation/sidebar/CustomAttributes.vue'
import { useCustomAttributeStore } from '@/stores/customAttributes'
import ContactNotes from '@/features/contact/ContactNotes.vue'
import PreviousConversations from '@/features/conversation/sidebar/PreviousConversations.vue'
import ConversationSideBarPageVisits from '@/features/conversation/sidebar/ConversationSideBarPageVisits.vue'
import SelectComboBox from '@main/components/combobox/SelectCombobox.vue'
import SelectAgentCombobox from '@main/components/combobox/SelectAgentCombobox.vue'
import SelectTeamCombobox from '@main/components/combobox/SelectTeamCombobox.vue'
import SelectTagCombobox from '@main/components/combobox/SelectTagCombobox.vue'
import { TAG_ACTION, CONVERSATION_DEFAULT_STATUSES } from '@/constants/conversation'
import { permissions as perms } from '@/constants/permissions.js'
import { useCommandPalette } from '@main/features/command/useCommandPalette'
import { SNOOZE_COMMAND } from '@main/features/command/providers/useConversationCommands'
import api from '@/api'

// Same pill treatment as the inbox filter chips.
const SIDEBAR_TAB_CLASS =
  'inline-flex shrink-0 items-center justify-center whitespace-nowrap rounded-full border px-2.5 py-1 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 data-[state=active]:border-primary-border data-[state=active]:bg-primary-soft data-[state=active]:text-primary-hover data-[state=active]:shadow-none'
const SIDEBAR_TAB_IDLE_CLASS =
  'border-transparent text-muted-foreground can-hover:hover:bg-surface-2 can-hover:hover:text-ink'

const sidebarTabClass = (value) => [
  SIDEBAR_TAB_CLASS,
  activeTab.value === value ? '' : SIDEBAR_TAB_IDLE_CLASS
]
const KV_ROW_CLASS = 'flex w-full items-center justify-between gap-3 text-left text-[13px]'

const customAttributeStore = useCustomAttributeStore()
const emitter = useEmitter()
const conversationStore = useConversationStore()
const userStore = useUserStore()
const aiAssistantStore = useAIAssistantStore()
const activeTab = useStorage('conversation-sidebar-tab', 'details')
const copilotPointerOpened = ref(false)
const notesPanel = ref(null)
const historySearchOpen = ref(false)
const historySearchTerm = ref('')
const historySearchInput = ref(null)

const openHistorySearch = () => {
  historySearchOpen.value = true
  nextTick(() => historySearchInput.value?.$el?.focus())
}

const closeHistorySearch = () => {
  historySearchOpen.value = false
  historySearchTerm.value = ''
}
const { t, locale } = useI18n()
customAttributeStore.fetchCustomAttributes()

const canReadNotes = computed(() => userStore.can('contact_notes:read'))

const palette = useCommandPalette()

const handleUpdateStatus = (status) => {
  if (status === CONVERSATION_DEFAULT_STATUSES.SNOOZED) {
    palette.openPalette({ parent: SNOOZE_COMMAND })
    return
  }
  conversationStore.updateStatus(conversationStore.current.uuid, status)
}

const initiatedAt = computed(() =>
  conversationStore.current?.created_at
    ? formatMessageTimestamp(conversationStore.current.created_at, locale.value)
    : '-'
)

const slaTargets = computed(() => {
  const conversation = conversationStore.current || {}
  return [
    {
      key: 'first',
      label: t('conversation.sidebar.firstResponse'),
      dueAt: conversation.first_response_deadline_at,
      actualAt: conversation.first_reply_at
    },
    {
      key: 'next',
      label: t('conversation.sidebar.nextResponse'),
      dueAt: conversation.next_response_deadline_at,
      actualAt: conversation.next_response_met_at
    },
    {
      key: 'resolution',
      label: t('conversation.sidebar.resolutionTarget'),
      dueAt: conversation.resolution_deadline_at,
      actualAt: conversation.resolved_at
    }
  ]
    .filter((target) => target.dueAt)
    .map((target) => ({
      ...target,
      time: formatMessageTimestamp(target.actualAt || target.dueAt, locale.value)
    }))
})

const formatDuration = (minutes) => {
  const total = Math.max(1, Math.round(minutes))
  const hours = Math.floor(total / 60)
  const rest = total % 60
  if (!hours) return `${rest}m`
  return rest ? `${hours}h ${rest}m` : `${hours}h`
}

const firstReplyProgress = computed(() => {
  const conversation = conversationStore.current || {}
  if (!conversation.created_at || !conversation.first_response_deadline_at) return null
  const created = new Date(conversation.created_at)
  const due = new Date(conversation.first_response_deadline_at)
  const targetMinutes = (due - created) / 60000
  if (targetMinutes <= 0) return null

  const repliedAt = conversation.first_reply_at ? new Date(conversation.first_reply_at) : new Date()
  const elapsedMinutes = Math.max(0, (repliedAt - created) / 60000)
  const remainingMinutes = targetMinutes - elapsedMinutes
  const met = !!conversation.first_reply_at
  const overdueMinutes = met ? (repliedAt - due) / 60000 : -remainingMinutes
  const overdue = overdueMinutes > 0

  return {
    total: formatDuration(targetMinutes),
    percent: Math.min(100, Math.round((elapsedMinutes / targetMinutes) * 100)),
    tone: overdue ? 'bg-destructive' : met ? 'bg-success' : 'bg-warning',
    note: overdue
      ? `${t('sla.overdueBy')} ${formatDuration(overdueMinutes)}`
      : met
        ? t('sla.met')
        : t('conversation.sidebar.slaRemaining', { value: formatDuration(remainingMinutes) })
  }
})

const onTagsChange = (newTags) => {
  const conv = conversationStore.current
  if (!conv) return
  const current = conv.tags || []
  if (newTags.length === current.length && newTags.every((tag) => current.includes(tag))) return
  conversationStore.updateConversationTags(conv.uuid, TAG_ACTION.SET, newTags)
}

const isClassifying = ref(false)
const canClassify = computed(
  () =>
    userStore.can(perms.CONVERSATIONS_UPDATE_TEAM_ASSIGNEE) &&
    userStore.can(perms.CONVERSATIONS_UPDATE_PRIORITY) &&
    userStore.can(perms.CONVERSATIONS_UPDATE_TAGS) &&
    aiAssistantStore.classificationAssistants.length > 0
)

const classifyConversation = async () => {
  const conversation = conversationStore.current
  if (!conversation || isClassifying.value) return
  try {
    isClassifying.value = true
    await api.classifyConversation(conversation.uuid)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('conversation.reclassifyQueued')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isClassifying.value = false
  }
}

const isSuggestingTags = ref(false)
const tagSuggestions = ref([])

// Suggestions belong to one conversation; drop them when the sidebar switches so they never leak.
watch(
  () => conversationStore.current?.uuid,
  () => {
    tagSuggestions.value = []
  }
)

const suggestTags = async () => {
  const conv = conversationStore.current
  if (!conv || isSuggestingTags.value) return
  const uuid = conv.uuid
  isSuggestingTags.value = true
  try {
    const resp = await api.aiSuggestTags({ conversation_uuid: uuid })
    if (conversationStore.current?.uuid !== uuid) return
    const current = conversationStore.current.tags || []
    const suggestions = (resp.data.data || []).filter((tag) => !current.includes(tag))
    if (suggestions.length === 0) {
      tagSuggestions.value = []
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
        description: t('conversation.sidebar.noTagSuggestions')
      })
      return
    }
    tagSuggestions.value = suggestions
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isSuggestingTags.value = false
  }
}

const onPaletteAction = (action) => {
  if (action === CONVERSATION_ACTIONS.SUGGEST_TAGS) suggestTags()
}

onMounted(() => {
  emitter.on(EMITTER_EVENTS.CONVERSATION_ACTION, onPaletteAction)
  aiAssistantStore.loadAssistants()
})
onUnmounted(() => emitter.off(EMITTER_EVENTS.CONVERSATION_ACTION, onPaletteAction))

const applySuggestedTag = (tag) => {
  const conv = conversationStore.current
  if (!conv) return
  const current = conv.tags || []
  if (!current.includes(tag)) onTagsChange([...current, tag])
  tagSuggestions.value = tagSuggestions.value.filter((suggestion) => suggestion !== tag)
}

const priorityOptions = computed(() => conversationStore.priorityOptions)
const canUpdatePriority = computed(() => userStore.can(perms.CONVERSATIONS_UPDATE_PRIORITY))
const nextPriority = computed(() => {
  const options = priorityOptions.value
  if (!options.length) return null
  const current = String(conversationStore.current?.priority || '').toLowerCase()
  const index = options.findIndex(option => String(option.label).toLowerCase() === current)
  return options[index + 1] || null
})
const promoteLabel = computed(() =>
  nextPriority.value
    ? t('priority.promoteTo', { priority: localizePriority(t, nextPriority.value.label) })
    : t('priority.alreadyHighest')
)
const isPromoting = ref(false)
const promotePriority = async () => {
  if (!nextPriority.value || isPromoting.value) return
  isPromoting.value = true
  try {
    const result = await conversationStore.promotePriority()
    if (result) {
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
        description: t('priority.promotedTo', { priority: localizePriority(t, result.priority) })
      })
    }
  } finally {
    isPromoting.value = false
  }
}

const handleAssignedUserChange = (id) => {
  conversationStore.updateAssignee('user', {
    assignee_id: parseInt(id)
  })
}

const handleAssignedTeamChange = (id) => {
  conversationStore.updateAssignee('team', {
    assignee_id: parseInt(id)
  })
}

const handleRemoveAssignee = (type) => {
  conversationStore.removeAssignee(type)
}

const handlePriorityChange = (priority) => {
  conversationStore.updatePriority(priority)
}

const selectAgent = (agent) => {
  if (agent.value === 'none') {
    handleRemoveAssignee('user')
    return
  }
  conversationStore.current.assigned_user_id = agent.value
  handleAssignedUserChange(agent.value)
}

const selectTeam = (team) => {
  if (team.value === 'none') {
    handleRemoveAssignee('team')
    return
  }
  handleAssignedTeamChange(team.value)
}

const selectPriority = (priority) => {
  conversationStore.current.priority = priority.label
  conversationStore.current.priority_id = priority.value
  handlePriorityChange(priority.label)
}

const updateContactCustomAttributes = async (attributes) => {
  const conv = conversationStore.current
  let previousAttributes = conv.contact.custom_attributes
  try {
    conv.contact.custom_attributes = attributes
    await api.updateContactCustomAttribute(conv.uuid, attributes)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
    conv.contact.custom_attributes = previousAttributes
  }
}
</script>

<style scoped>
.copilot-entry {
  @apply transition-opacity duration-100 ease-out;

  @starting-style {
    opacity: 0.85;
  }
}

@media (prefers-reduced-motion: reduce) {
  .copilot-entry {
    transition-duration: 60ms;

    @starting-style {
      opacity: 0.95;
    }
  }
}
</style>
