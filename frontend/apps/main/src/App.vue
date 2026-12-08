<template>
  <div>
    <SidebarProvider>
      <header class="flex h-[60px] shrink-0 items-center gap-4 border-b border-border bg-surface px-4">
      <router-link :to="{ name: 'inboxes' }" class="flex shrink-0 items-center gap-2.5 text-[15px] font-bold tracking-tight">
        <span class="grid size-7 place-items-center rounded-[7px] bg-primary font-mono text-[13px] font-medium text-primary-ink">LD</span>
        <span class="max-lg:hidden">LibreDesk</span>
      </router-link>
      <span class="hidden h-[22px] w-px bg-border md:block" aria-hidden="true"></span>
      <span class="hidden items-center gap-2 rounded-lg border border-border px-2 py-1 text-[13px] font-semibold text-ink-soft md:inline-flex">
        <span class="size-[7px] rounded-full bg-primary" aria-hidden="true"></span>
        <span class="sr-only">{{ t('globals.terms.workspace') }}</span>
        {{ workspaceName }}
      </span>
      <div class="relative hidden w-[360px] max-w-[360px] shrink-0 md:block">
        <Search class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-text-muted" aria-hidden="true" />
        <button
          id="globalSearch"
          type="button"
          class="absolute inset-0 z-10 h-full w-full cursor-pointer rounded-lg"
          :aria-label="t('globals.terms.search')"
          @click="openCommandPalette"
        />
        <div
          class="h-8 w-full rounded-lg border border-border bg-surface-2 pl-8 pr-[52px] text-[13px] text-ink outline-none transition-colors placeholder:text-text-muted focus:border-primary focus:bg-surface focus:shadow-[0_0_0_3px_hsl(var(--primary-soft))]"
          aria-hidden="true"
        >{{ t('globals.terms.search') }}</div>
        <kbd class="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 rounded border border-border bg-surface px-1 py-0.5 font-mono text-xs text-text-muted">⌘K</kbd>
      </div>
      <div class="ml-auto flex items-center gap-1">
        <Tooltip>
          <TooltipTrigger as-child>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="size-[34px] text-text-muted hover:bg-surface-3 hover:text-ink [&_svg]:size-[18px]"
              :aria-label="t(activeTheme === 'dark' ? 'globals.terms.light' : 'globals.terms.dark')"
              @click="toggleTheme"
            >
              <Sun v-if="activeTheme === 'dark'" aria-hidden="true" />
              <Moon v-else aria-hidden="true" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{{ t(activeTheme === 'dark' ? 'globals.terms.light' : 'globals.terms.dark') }}</TooltipContent>
        </Tooltip>
        <NotificationBell />
        <SidebarNavUser />
      </div>
      </header>
    </SidebarProvider>

    <div class="flex h-dvh w-full flex-col overflow-hidden bg-canvas text-foreground">
      <div class="flex min-h-0 flex-1">
      <SidebarProvider v-if="!isMobile" style="--sidebar-width: 3rem" class="z-50 w-auto">
        <ShadcnSidebar collapsible="none" class="overflow-hidden rounded-r-xl">
          <SidebarContent>
            <SidebarGroup>
              <SidebarGroupContent>
                <SidebarMenu>
                  <PrimaryNavItems variant="rail" />
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          </SidebarContent>
          <SidebarFooter>
            <SidebarMenu>
              <SidebarMenuItem class="flex justify-center">
                <div class="flex items-center gap-1.5 text-text-muted">
                  <span
                    class="size-[7px] rounded-full"
                    :class="availabilityStatus === 'away' ? 'bg-warning' : 'bg-success'"
                    aria-hidden="true"
                  ></span>
                  <span class="sr-only">{{ availabilityLabel }}</span>
                </div>
              </SidebarMenuItem>
              <SidebarMenuItem class="flex justify-center font-mono text-[11px] text-faint">v0.1.0</SidebarMenuItem>
            </SidebarMenu>
          </SidebarFooter>
        </ShadcnSidebar>
      </SidebarProvider>

    <!-- Main sidebar that collapses -->
    <div class="flex-1 min-w-0">
      <Sidebar
        :userTeams="userStore.teams"
        :userViews="viewStore.views"
        :sharedViews="sharedViewStore.sharedViewList"
        @create-view="createView"
        @edit-view="editView"
        @delete-view="deleteView"
        @create-conversation="openCreateConversation()"
      >
        <div
          class="flex h-full min-h-0 flex-col overflow-hidden rounded-tl-xl"
          :class="
            route.path.startsWith('/inboxes') && route.name !== 'search'
              ? 'bg-canvas'
              : 'border border-border bg-card'
          "
        >
          <ConnectionBanner />

          <!-- Show admin banner only in admin routes -->
          <AdminBanner v-if="route.path.startsWith('/admin')" />

          <!-- Common header for all pages -->
          <PageHeader />

          <!-- Main content -->
          <RouterView class="min-h-0 flex-1" />
        </div>
        <ViewForm v-model:openDialog="openCreateViewForm" v-model:view="view" />
        </Sidebar>
      </div>
    </div>
    </div>
  </div>

  <!-- Command box -->
  <Command />

  <!-- Create conversation dialog -->
  <CreateConversation
    v-if="openCreateConversationDialog"
    ref="createConversationRef"
    v-model="openCreateConversationDialog"
    :initial-contact="createConversationContact"
    :start-minimized="createConversationMinimized"
  />

  <KeyboardShortcutsDialog v-model:open="showShortcuts" />
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useColorMode, useStorage } from '@vueuse/core'
import { RouterView } from 'vue-router'
import { Moon, Search, Sun } from 'lucide-vue-next'
import { useUserStore } from './stores/user'
import { initWS } from './websocket.js'
import { EMITTER_EVENTS } from './constants/emitterEvents.js'
import { useEmitter } from './composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useConversationStore } from './stores/conversation'
import { CONVERSATION_LIST_TYPE } from './constants/conversation'
import { useInboxStore } from './stores/inbox'
import { useUsersStore } from './stores/users'
import { useTeamStore } from './stores/team'
import { useSlaStore } from './stores/sla'
import { useSharedViewStore } from './stores/sharedView'
import { useTagStore } from './stores/tag'
import { useCustomAttributeStore } from './stores/customAttributes'
import { useIdleDetection } from './composables/useIdleDetection'
import { useNotificationStore } from './stores/notification'
import { useAiPromptStore } from '@main/stores/aiPrompt'
import { useViewStore } from './stores/view'
import { useKeyboardShortcutsDialog } from './composables/useKeyboardShortcutsDialog'
import { useCommandPalette } from '@/features/command/useCommandPalette'
import KeyboardShortcutsDialog from './components/KeyboardShortcutsDialog.vue'
import { initAudioContext } from '@shared-ui/composables/useNotificationSound'
import PageHeader from './components/layout/PageHeader.vue'
import ViewForm from '@/features/view/ViewForm.vue'
import AdminBanner from '@/components/banner/AdminBanner.vue'
import ConnectionBanner from '@/components/banner/ConnectionBanner.vue'
import { toast as sooner } from 'vue-sonner'
import Sidebar from '@main/components/sidebar/Sidebar.vue'
import Command from '@/features/command/CommandBox.vue'
import CreateConversation from '@/features/conversation/CreateConversation.vue'
import { hasNewConversationDraft } from '@/features/conversation/useNewConversationDraft.js'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import {
  Sidebar as ShadcnSidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarMenu,
  SidebarGroupContent,
  SidebarMenuItem,
  SidebarProvider
} from '@shared-ui/components/ui/sidebar'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { Button } from '@shared-ui/components/ui/button'
import NotificationBell from '@main/components/sidebar/NotificationBell.vue'
import SidebarNavUser from '@main/components/sidebar/SidebarNavUser.vue'
import PrimaryNavItems from '@main/components/sidebar/PrimaryNavItems.vue'
import { useIsMobile } from '@shared-ui/composables'
import api from '@main/api'
import { usePushNotifications } from '@/composables/usePushNotifications'

const route = useRoute()
const emitter = useEmitter()
const isMobile = useIsMobile()
const { t } = useI18n()
const { store: themePreference, state: colorMode } = useColorMode()
const { open: showShortcuts } = useKeyboardShortcutsDialog()
const palette = useCommandPalette()

const activeTheme = computed(() => colorMode.value)
const availabilityStatus = computed(() =>
  ['away_manual', 'away_and_reassigning'].includes(userStore.user.availability_status)
    ? 'away'
    : 'online'
)
const availabilityLabel = computed(() =>
  t(availabilityStatus.value === 'away' ? 'globals.terms.away' : 'globals.terms.online')
)

const openCommandPalette = () => palette.openPalette()

const toggleTheme = () => {
  themePreference.value = activeTheme.value === 'dark' ? 'light' : 'dark'
}

// Remember last inbox path so navigating back from admin/contacts/reports restores it
const lastInboxPath = useStorage('lastInboxPath', '')
const userStore = useUserStore()
const conversationStore = useConversationStore()
watch(
  () => route.path,
  (path) => {
    if (path.startsWith('/inboxes') && path !== '/inboxes/search') {
      lastInboxPath.value = path
    }
  },
  { immediate: true }
)

// Opening a conversation inside an inbox does not change the inbox path used here.
watch(
  () => route.path.replace(/\/conversation\/.*$/, ''),
  (inboxPath) => {
    if (inboxPath.startsWith('/inboxes') && inboxPath !== '/inboxes/search') {
      conversationStore.fetchSidebarCounts()
    }
  }
)
const usersStore = useUsersStore()
const teamStore = useTeamStore()
const inboxStore = useInboxStore()
const slaStore = useSlaStore()
const sharedViewStore = useSharedViewStore()
const tagStore = useTagStore()
const customAttributeStore = useCustomAttributeStore()
const viewStore = useViewStore()
const view = ref({})
const openCreateViewForm = ref(false)
const hasSavedDraft = hasNewConversationDraft(window.localStorage)
const openCreateConversationDialog = ref(hasSavedDraft)
const createConversationContact = ref(null)
const createConversationMinimized = ref(hasSavedDraft)
const createConversationRef = ref(null)
const notificationStore = useNotificationStore()
const aiPromptStore = useAiPromptStore()
const pushNotifications = usePushNotifications()

const workspaceName = computed(() => userStore.teams[0]?.name || userStore.getFullName)

// Update browser tab title with unread notification count.
// Watch both unreadCount and route so the prefix is preserved after navigation.
watch([() => notificationStore.unreadCount, () => route.fullPath], ([count]) => {
  const base = document.title.replace(/^\(\d+\)\s*/, '')
  document.title = count > 0 ? `(${count}) ${base}` : base
})

initWS()
useIdleDetection()

// Unlock audio on first user interaction (browser autoplay policy)
const unlockAudio = () => {
  initAudioContext()
  document.removeEventListener('click', unlockAudio)
  document.removeEventListener('touchstart', unlockAudio)
}
document.addEventListener('click', unlockAudio)
document.addEventListener('touchstart', unlockAudio)

onMounted(() => {
  initToaster()
  listenViewRefresh()
  emitter.on(EMITTER_EVENTS.OPEN_CREATE_CONVERSATION, openCreateConversation)
  emitter.on(EMITTER_EVENTS.OPEN_VIEW_FORM, createView)
  initStores()
})

const openCreateConversation = ({ contact = null } = {}) => {
  createConversationContact.value = contact
  createConversationMinimized.value = false
  createConversationRef.value?.restore()
  openCreateConversationDialog.value = true
}

// Initialize data stores
const initStores = async () => {
  if (!userStore.userID) {
    await userStore.getCurrentUser()
  }
  await Promise.allSettled([
    viewStore.fetchViews(),
    sharedViewStore.loadSharedViews(),
    conversationStore.fetchStatuses(),
    conversationStore.fetchPriorities(),
    conversationStore.fetchAllDrafts(),
    usersStore.fetchUsers(),
    teamStore.fetchTeams(),
    inboxStore.fetchInboxes(),
    slaStore.fetchSlas(),
    tagStore.fetchTags(),
    customAttributeStore.fetchCustomAttributes(),
    aiPromptStore.fetchPrompts(),
    refreshPushSubscription()
  ])
}

const refreshPushSubscription = async () => {
  const { data } = await api.getNotificationPreferences()
  await pushNotifications.refresh(data.data.vapid_public_key, data.data.push_endpoints)
}

const createView = () => {
  view.value = {}
  openCreateViewForm.value = true
}

const editView = (v) => {
  view.value = { ...v }
  openCreateViewForm.value = true
}

const deleteView = async (view) => {
  try {
    await api.deleteView(view.id)
    emitter.emit(EMITTER_EVENTS.REFRESH_LIST, { model: 'view' })
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.deletedSuccessfully')
    })
  } catch (err) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(err).message
    })
  }
}

const initToaster = () => {
  emitter.on(EMITTER_EVENTS.SHOW_TOAST, (message) => {
    if (!message.description) return
    if (message.variant === 'destructive') {
      sooner.error(message.description)
    } else if (message.variant === 'warning') {
      sooner.warning(message.description)
    } else if (message.variant === 'info') {
      sooner.info(message.description)
    } else {
      sooner.success(message.description)
    }
  })
}

const listenViewRefresh = () => {
  emitter.on(EMITTER_EVENTS.REFRESH_LIST, refreshViews)
}

const refreshViews = async (data) => {
  openCreateViewForm.value = false
  // TODO: move model to constants.
  if (data?.model === 'view') {
    await viewStore.fetchViews()
    if (data.id) conversationStore.fetchViewCount(data.id)
    else conversationStore.fetchSidebarCounts({ force: true })
    const openID = route.params.viewID
    // If the open view was edited its filters may have changed, refetch.
    if (openID && viewStore.views.some((v) => String(v.id) === String(openID))) {
      // Reset list and fetch conversations.
      conversationStore.resetConversations()
      conversationStore.fetchConversationsList(true, CONVERSATION_LIST_TYPE.VIEW, 0, [], openID)
    }
  }
}
</script>

<style scoped>
:deep(.group\/sidebar-wrapper) {
  min-height: auto !important;
  height: 100%;
}
</style>
