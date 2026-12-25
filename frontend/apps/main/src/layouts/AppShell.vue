<template>
  <SidebarProvider
    :open="sidebarOpen"
    class="flex h-dvh w-full flex-col gap-0 bg-surface"
    @update:open="setSidebarOpen"
  >
    <AppTopbar :brand-name="brandName" />

    <div class="flex min-h-0 flex-1 overflow-hidden bg-surface">
      <PrimarySidebar v-if="!isMobile" />

      <main class="min-w-0 flex-1 overflow-hidden bg-surface">
        <div class="flex h-full min-h-0 flex-col overflow-hidden rounded-xl bg-canvas">
          <ConnectionBanner />
          <TwoFactorGraceBanner />
          <AdminBanner v-if="route.path.startsWith('/admin')" />
          <PageHeader />
          <RouterView class="min-h-0 flex-1" />
        </div>
      </main>
    </div>

    <Sidebar v-if="isMobile" collapsible="offcanvas">
      <div class="flex h-full flex-col bg-surface text-foreground">
        <div class="flex h-14 shrink-0 items-center border-b border-border px-4">
          <img
            v-if="logoUrl"
            :src="logoUrl"
            :alt="brandName"
            class="h-8 w-auto max-w-[180px] object-contain"
          />
          <span v-else class="text-[15px] font-bold tracking-tight text-ink">{{ brandName }}</span>
        </div>
        <div class="min-h-0 flex-1 overflow-y-auto px-2 py-3">
          <PrimaryNavItems />
          <SidebarSectionNav v-if="showMobileSectionNav" class="mt-4 border-t border-border pt-3" />
        </div>
        <div class="shrink-0 border-t border-border p-2">
          <SidebarMenu>
            <SidebarMenuItem v-if="!isPortal">
              <NotificationBell />
            </SidebarMenuItem>
            <SidebarMenuItem>
              <SidebarNavUser />
            </SidebarMenuItem>
          </SidebarMenu>
        </div>
      </div>
    </Sidebar>

    <ViewForm v-if="!isPortal" v-model:openDialog="openViewForm" v-model:view="editingView" />
  </SidebarProvider>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import { useDocumentVisibility, useIntervalFn } from '@vueuse/core'
import { useIsMobile } from '@shared-ui/composables'
import {
  Sidebar,
  SidebarMenu,
  SidebarMenuItem,
  SidebarProvider
} from '@shared-ui/components/ui/sidebar'
import AppTopbar from '@main/components/layout/AppTopbar.vue'
import PrimarySidebar from '@main/components/sidebar/PrimarySidebar.vue'
import PrimaryNavItems from '@main/components/sidebar/PrimaryNavItems.vue'
import SidebarSectionNav from '@main/components/sidebar/SidebarSectionNav.vue'
import SidebarNavUser from '@main/components/sidebar/SidebarNavUser.vue'
import NotificationBell from '@main/components/sidebar/NotificationBell.vue'
import PageHeader from '@main/components/layout/PageHeader.vue'
import AdminBanner from '@main/components/banner/AdminBanner.vue'
import ConnectionBanner from '@main/components/banner/ConnectionBanner.vue'
import TwoFactorGraceBanner from '@main/components/banner/TwoFactorGraceBanner.vue'
import ViewForm from '@main/features/view/ViewForm.vue'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { useViewStore } from '@main/stores/view'
import { usePortalStore } from '@main/stores/portal'
import { useConversationStore } from '@main/stores/conversation'
import { useEmitter } from '@main/composables/useEmitter'
import { useAutoCollapseSidebar } from '@main/composables/useAutoCollapseSidebar'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents'
import { CONVERSATION_LIST_TYPE } from '@main/constants/conversation'
import { isPortalAccountPath } from '@main/constants/navigation'
import { resolveBrandName } from '@shared-ui/utils/brand'

const route = useRoute()
const isMobile = useIsMobile()
const { open: sidebarOpen, setOpen: setSidebarOpen } = useAutoCollapseSidebar()
const portalStore = usePortalStore()
const isPortal = computed(() => portalStore.isContact)
const isPortalAccountRoute = computed(() => isPortalAccountPath(route.path))
const showMobileSectionNav = computed(
  () => !route.path.startsWith('/admin') && (!isPortal.value || isPortalAccountRoute.value)
)
const appSettingsStore = useAppSettingsStore()
const viewStore = useViewStore()
const conversationStore = useConversationStore()
const emitter = useEmitter()
const openViewForm = ref(false)
const editingView = ref({})

const brandName = computed(() => resolveBrandName(appSettingsStore.public_config))
const logoUrl = computed(() => appSettingsStore.public_config['app.logo_url'] || '')

const isInboxRoute = computed(() => route.path.startsWith('/inboxes') && route.name !== 'search')

const visibility = useDocumentVisibility()
const { pause, resume } = useIntervalFn(
  () => conversationStore.fetchSidebarCounts({ force: true }),
  120_000,
  { immediate: false }
)
watch(
  [visibility, isInboxRoute, isPortal],
  ([visible, inbox, portal]) => {
    if (portal || visible !== 'visible') {
      pause()
      return
    }
    conversationStore.fetchSidebarCounts()
    if (inbox) resume()
    else pause()
  },
  { immediate: true }
)

const handleOpenViewForm = (view = null) => {
  editingView.value = view ? { ...view } : {}
  openViewForm.value = true
}

const refreshViews = async (data) => {
  if (data.model !== 'view') return
  openViewForm.value = false
  await viewStore.fetchViews()
  if (data.id) conversationStore.fetchViewCount(data.id)
  else conversationStore.fetchSidebarCounts({ force: true })
  const openID = route.params.viewID
  if (openID && viewStore.views.some((view) => String(view.id) === String(openID))) {
    conversationStore.resetConversations()
    conversationStore.fetchConversationsList(true, CONVERSATION_LIST_TYPE.VIEW, 0, [], openID)
  }
}

onMounted(() => {
  emitter.on(EMITTER_EVENTS.OPEN_VIEW_FORM, handleOpenViewForm)
  emitter.on(EMITTER_EVENTS.REFRESH_LIST, refreshViews)
})
onUnmounted(() => {
  emitter.off(EMITTER_EVENTS.OPEN_VIEW_FORM, handleOpenViewForm)
  emitter.off(EMITTER_EVENTS.REFRESH_LIST, refreshViews)
})
</script>
