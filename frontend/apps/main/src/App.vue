<template>
  <AppShell />

  <Command />

  <CreateConversation
    v-if="!isPortal && openCreateConversationDialog"
    ref="createConversationRef"
    v-model="openCreateConversationDialog"
    :initial-contact="createConversationContact"
    :start-minimized="createConversationMinimized"
  />

  <KeyboardShortcutsDialog v-if="!isPortal" v-model:open="showShortcuts" />
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useStorage } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { useUserStore } from './stores/user'
import { usePortalStore } from './stores/portal'
import { initWS } from './websocket.js'
import { closePortalWS, initPortalWS } from './portalWebSocket.js'
import { EMITTER_EVENTS } from './constants/emitterEvents.js'
import { useEmitter } from './composables/useEmitter'
import { useConversationStore } from './stores/conversation'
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
import KeyboardShortcutsDialog from './components/KeyboardShortcutsDialog.vue'
import { initAudioContext } from '@shared-ui/composables/useNotificationSound'
import { toast as sooner } from 'vue-sonner'
import Command from '@/features/command/CommandBox.vue'
import CreateConversation from '@/features/conversation/CreateConversation.vue'
import { hasNewConversationDraft } from '@/features/conversation/useNewConversationDraft.js'
import api from '@main/api'
import { isPrimaryInboxPath } from '@main/utils/inboxPath'
import { usePushNotifications } from '@/composables/usePushNotifications'
import AppShell from '@main/layouts/AppShell.vue'

const route = useRoute()
const emitter = useEmitter()
const portalStore = usePortalStore()
// Contacts use the same shell but never load agent-only data or sockets.
const isPortal = computed(() => portalStore.isContact)

// Remember last inbox path so navigating back from admin/contacts/reports restores it
const lastInboxPath = useStorage('lastInboxPath', '')
const userStore = useUserStore()
const conversationStore = useConversationStore()
watch(
  () => route.path,
  (path) => {
    if (isPrimaryInboxPath(path)) {
      lastInboxPath.value = path
    }
  },
  { immediate: true }
)

// Opening a conversation inside an inbox does not change the inbox path used here.
watch(
  () => route.path.replace(/\/conversation\/.*$/, ''),
  (inboxPath) => {
    if (inboxPath.startsWith('/inboxes') && inboxPath !== '/inboxes/search' && inboxPath !== '/inboxes/livechat') {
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
const { open: showShortcuts } = useKeyboardShortcutsDialog()
const hasSavedDraft = hasNewConversationDraft(window.localStorage)
const openCreateConversationDialog = ref(hasSavedDraft)
const createConversationContact = ref(null)
const createConversationMinimized = ref(hasSavedDraft)
const createConversationRef = ref(null)
const notificationStore = useNotificationStore()
const aiPromptStore = useAiPromptStore()
const pushNotifications = usePushNotifications()
let appStoresInitialized = false

// Update browser tab title with unread notification count.
// Watch both unreadCount and route so the prefix is preserved after navigation.
watch([() => notificationStore.unreadCount, () => route.fullPath], ([count]) => {
  const base = document.title.replace(/^\(\d+\)\s*/, '')
  document.title = count > 0 ? `(${count}) ${base}` : base
})

if (!isPortal.value) {
  initWS()
  useIdleDetection()
} else {
  initPortalWS()
}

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
  if (isPortal.value) {
    portalStore.fetchConfig().catch(() => null)
    return
  }
  if (route.query.setup2fa !== '1') {
    initAppStores()
  } else {
    userStore.getCurrentUser().catch(() => null)
  }
})

onBeforeUnmount(() => {
  closePortalWS()
})

// The setup page shares this App.vue root, so initialize the rest of the app
// once the agent leaves setup instead of waiting for a full page reload.
watch(
  () => route.query.setup2fa,
  (setup2fa) => {
    if (setup2fa !== '1') initAppStores()
  }
)

const initAppStores = () => {
  if (isPortal.value || appStoresInitialized) return
  appStoresInitialized = true
  emitter.on(EMITTER_EVENTS.OPEN_CREATE_CONVERSATION, openCreateConversation)
  initStores()
}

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
</script>
