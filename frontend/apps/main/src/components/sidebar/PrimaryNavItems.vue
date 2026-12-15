<template>
  <nav class="flex flex-col gap-1" aria-label="Primary navigation">
    <p v-if="!collapsed" class="app-nav-label">{{ t('globals.terms.workspace') }}</p>

    <router-link
      v-for="item in items"
      :key="item.key"
      :to="item.to"
      class="app-nav-item"
      :class="collapsed && 'justify-center px-0'"
      :aria-current="item.isActive ? 'page' : undefined"
      :title="collapsed ? item.label : undefined"
    >
      <component :is="item.icon" class="size-[18px] shrink-0" aria-hidden="true" />
      <span v-if="!collapsed" class="min-w-0 flex-1 truncate">{{ item.label }}</span>
      <span
        v-if="!collapsed && (item.showCount || item.count > 0)"
        class="app-nav-count"
        :aria-label="t(item.countLabel || 'globals.terms.conversation', item.count)"
      >
        {{ item.showCount && item.count === 0 ? '0' : item.count > 99 ? '99+' : item.count }}
      </span>
    </router-link>
  </nav>
</template>

<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import { BookUser, FileLineChart, Inbox, MessageSquare, Plus, Settings } from 'lucide-vue-next'
import { useIsMobile } from '@shared-ui/composables'
import { useUserStore } from '@main/stores/user'
import { usePortalStore } from '@main/stores/portal'
import { usePortalTicketsStore } from '@main/stores/portalTickets'
import { useConversationStore } from '@main/stores/conversation'
import { permissions } from '@main/constants/permissions'

defineProps({
  collapsed: { type: Boolean, default: false }
})

const route = useRoute()
const { t } = useI18n()
const userStore = useUserStore()
const portalStore = usePortalStore()
const portalTickets = usePortalTicketsStore()
const conversationStore = useConversationStore()
const isMobile = useIsMobile()
const lastInboxPath = useStorage('lastInboxPath', '')

const inboxTarget = computed(() => {
  if (!lastInboxPath.value) return { name: 'inboxes' }
  if (lastInboxPath.value.startsWith('/inboxes/livechat')) return { name: 'inboxes' }
  if (!isMobile.value) return lastInboxPath.value
  return lastInboxPath.value.replace(/\/conversation\/[^/]+$/, '') || { name: 'inboxes' }
})

const canReadAllConversations = computed(() => userStore.can(permissions.CONVERSATIONS_READ_ALL))

watch(
  () => portalStore.isContact,
  (isContact) => {
    if (isContact) portalTickets.fetchCount()
  },
  { immediate: true }
)

// Customers share the sidebar; their inbox is the list of tickets they raised.
const portalItems = computed(() => {
  const items = [
    {
      key: 'portal-tickets',
      icon: Inbox,
      label: t('globals.terms.inbox', 1),
      to: { name: 'portal-tickets' },
      isActive:
        route.path === '/portal' ||
        (route.path.startsWith('/portal/tickets/') && route.name !== 'portal-new-ticket'),
      count: portalTickets.count,
      countLabel: 'globals.terms.myTicket',
      show: true
    }
  ]
  if (portalStore.config?.can_create) {
    items.push({
      key: 'portal-new-ticket',
      icon: Plus,
      label: t('globals.messages.newTicket'),
      to: { name: 'portal-new-ticket' },
      isActive: route.name === 'portal-new-ticket',
      count: 0,
      show: true
    })
  }
  return items
})

const items = computed(() => {
  if (portalStore.isContact) return portalItems.value
  return [
    {
      key: 'inbox',
      icon: Inbox,
      label: t('globals.terms.inbox'),
      to: inboxTarget.value,
      isActive: route.path.startsWith('/inboxes') && !route.path.startsWith('/inboxes/livechat'),
      // Without read-all the user only sees their own inbox, so show that count.
      count: canReadAllConversations.value
        ? conversationStore.sidebarCounts.all || 0
        : conversationStore.sidebarCounts.assigned || 0,
      countLabel: canReadAllConversations.value
        ? 'conversation.sidebarCounts.all'
        : 'conversation.sidebarCounts.assigned',
      showCount: true,
      show: true
    },
    {
      key: 'livechat',
      icon: MessageSquare,
      label: t('globals.terms.liveChat'),
      to: { name: 'livechat' },
      isActive: route.path.startsWith('/inboxes/livechat'),
      count: conversationStore.sidebarCounts.livechat || 0,
      countLabel: 'conversation.sidebarCounts.all',
      showCount: true,
      show: userStore.can(permissions.CONVERSATIONS_READ_ALL)
    },
    {
      key: 'contacts',
      icon: BookUser,
      label: t('globals.terms.contact', 2),
      to: { name: 'contacts' },
      isActive: route.path.startsWith('/contacts'),
      count: 0,
      show: userStore.can(permissions.CONTACTS_READ_ALL)
    },
    {
      key: 'reports',
      icon: FileLineChart,
      label: t('globals.terms.report', 2),
      to: { name: 'reports' },
      isActive: route.path.startsWith('/reports'),
      count: 0,
      show: userStore.hasReportTabPermissions
    },
    {
      key: 'settings',
      icon: Settings,
      label: t('globals.terms.settings'),
      to: {
        name: userStore.can(permissions.GENERAL_SETTINGS_MANAGE) ? 'general' : 'admin'
      },
      isActive: route.path.startsWith('/admin'),
      count: 0,
      show: userStore.hasAdminTabPermissions
    }
  ].filter((item) => item.show)
})
</script>
