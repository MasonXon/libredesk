<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageTitleBar
      :title="pageTitle"
      :description="t('portal.ticketsSubtitle')"
      :stats="stats"
      :action-label="portal.config?.can_create ? t('globals.messages.newTicket') : ''"
      :action-icon="Plus"
      @action="openNewTicket"
    />

    <ResizablePanelGroup
      direction="horizontal"
      class="min-h-0 w-full flex-1 px-2.5 pb-2.5"
      @layout="onLayoutChange"
    >
      <ResizablePanel
        v-if="!isMobile"
        :order="1"
        size-unit="px"
        :default-size="panelSizes[0]"
        :min-size="240"
        :max-size="560"
        class="min-w-0 overflow-hidden rounded-xl border border-border bg-background"
      >
        <PortalTicketListView />
      </ResizablePanel>

      <ResizableHandle
        v-if="!isMobile"
        class="w-2 bg-transparent after:w-2 can-hover:hover:after:bg-border"
        :aria-label="t('globals.terms.myTicket', 2)"
      />

      <PortalTicketListView
        v-if="isMobile"
        v-show="isListRoute"
        class="h-full w-full overflow-hidden rounded-xl border border-border bg-background"
      />

      <ResizablePanel
        v-show="!isMobile || !isListRoute"
        :order="2"
        :min-size="isMobile ? 100 : 30"
        class="min-w-0"
      >
        <router-view v-if="!isListRoute" v-slot="{ Component }">
          <component :is="Component" :key="route.params.number || route.name" />
        </router-view>
      </ResizablePanel>
    </ResizablePanelGroup>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import { Plus } from 'lucide-vue-next'
import PageTitleBar from '@main/components/layout/PageTitleBar.vue'
import PortalTicketListView from '@main/views/portal/PortalTicketListView.vue'
import { usePortalStore } from '@main/stores/portal'
import { usePortalTicketsStore } from '@main/stores/portalTickets'
import { useIsMobile } from '@shared-ui/composables'
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle
} from '@shared-ui/components/ui/resizable'

defineOptions({ name: 'PortalInboxLayout' })

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const isMobile = useIsMobile()
const portal = usePortalStore()
const portalTickets = usePortalTicketsStore()

const isListRoute = computed(() => route.name === 'portal-tickets')
const pageTitle = computed(() =>
  route.name === 'portal-new-ticket'
    ? t('globals.messages.newTicket')
    : t('globals.terms.myTicket', 1)
)
const panelSizes = useStorage('portalPanelSizesPx', [345, 0])

const stats = computed(() => [
  { label: t('globals.terms.myTicket', 2), value: portalTickets.total }
])

const openNewTicket = () => {
  router.push({ name: 'portal-new-ticket' })
}

const onLayoutChange = (sizes) => {
  if (sizes.length === 2) panelSizes.value = sizes
}

onMounted(() => {
  portal.fetchConfig().catch(() => null)
})
</script>
