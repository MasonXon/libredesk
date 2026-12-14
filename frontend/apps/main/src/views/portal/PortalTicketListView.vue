<template>
  <div class="flex h-full min-h-0 flex-col">
    <div
      class="flex min-h-[38px] shrink-0 items-center gap-[5px] border-b border-border px-[9px] py-[7px]"
    >
      <select
        :value="portalTickets.statusFilter"
        class="h-[26px] min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-xs text-ink"
        :aria-label="t('globals.terms.status', 1)"
        @change="portalTickets.fetchList($event.target.value, 1)"
      >
        <option value="">{{ t('globals.messages.all') }}</option>
        <option value="open">{{ t('globals.terms.inProgress') }}</option>
        <option value="resolved">{{ t('globals.terms.resolved') }}</option>
      </select>
      <button
        type="button"
        class="grid size-[26px] shrink-0 place-items-center rounded-md text-muted-foreground transition-colors duration-140 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50"
        :aria-label="t('globals.terms.refresh')"
        :title="t('globals.terms.refresh')"
        :disabled="portalTickets.loading || portalTickets.loadingMore"
        @click="portalTickets.refresh()"
      >
        <RefreshCw
          class="size-[18px] shrink-0"
          :class="{ 'animate-spin': portalTickets.loading }"
          aria-hidden="true"
        />
      </button>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
      <Error
        v-if="portalTickets.error"
        class="m-4"
        :errorMessage="portalTickets.error"
        :border="true"
      />

      <div
        v-if="portalTickets.loading && !portalTickets.tickets.length"
        class="flex justify-center py-10"
      >
        <Spinner />
      </div>

      <EmptyList
        v-else-if="showEmpty"
        class="px-4 py-8"
        :title="t('portal.noTickets')"
        :message="t('portal.ticketsSubtitle')"
        :icon="Inbox"
      />

      <div v-else class="divide-y divide-border">
        <PortalTicketListItem
          v-for="ticket in portalTickets.tickets"
          :key="ticket.reference_number"
          :ticket="ticket"
          :current="String(ticket.reference_number) === String(route.params.number)"
        />
      </div>

      <div
        v-if="!portalTickets.error && portalTickets.page < portalTickets.totalPages"
        class="flex items-center justify-center p-5"
      >
        <Button
          type="button"
          variant="ghost"
          size="sm"
          :disabled="portalTickets.loadingMore"
          :aria-busy="portalTickets.loadingMore || undefined"
          class="text-muted-foreground max-md:h-11 [&_svg]:size-3.5"
          @click="portalTickets.loadMore()"
        >
          <Loader2 v-if="portalTickets.loadingMore" class="animate-spin" aria-hidden="true" />
          {{ portalTickets.loadingMore ? t('globals.terms.loading') : t('globals.terms.loadMore') }}
        </Button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Inbox, Loader2, RefreshCw } from 'lucide-vue-next'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Spinner } from '@shared-ui/components/ui/spinner'
import EmptyList from '@main/features/conversation/list/ConversationEmptyList.vue'
import PortalTicketListItem from '@main/features/portal/PortalTicketListItem.vue'
import { usePortalTicketsStore } from '@main/stores/portalTickets'

const route = useRoute()
const { t } = useI18n()
const portalTickets = usePortalTicketsStore()

const showEmpty = computed(
  () => !portalTickets.loading && !portalTickets.error && !portalTickets.tickets.length
)

onMounted(() => {
  if (!portalTickets.initialized) portalTickets.fetchList(portalTickets.statusFilter, 1)
})
</script>
