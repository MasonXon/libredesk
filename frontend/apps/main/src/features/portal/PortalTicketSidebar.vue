<template>
  <div class="flex h-full flex-col overflow-y-auto p-4">
    <h3 class="text-sm font-semibold text-ink">{{ t('copilot.details') }}</h3>

    <dl class="mt-4 grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] items-start gap-x-3 gap-y-3">
      <dt class="text-xs text-muted-foreground">{{ t('globals.terms.referenceNumber') }}</dt>
      <dd class="min-w-0 text-right text-[12px] font-semibold">
        #{{ ticket.reference_number }}
      </dd>

      <dt class="text-xs text-muted-foreground">{{ t('globals.terms.status', 1) }}</dt>
      <dd class="min-w-0 text-right text-[12px] font-semibold">
        {{ portalStatusLabel(t, ticket.status_key || ticket.status_class, ticket.status_label) }}
      </dd>

      <template v-if="ticket.priority">
        <dt class="text-xs text-muted-foreground">{{ t('globals.terms.priority', 1) }}</dt>
        <dd class="min-w-0 text-right text-[12px] font-semibold">
          {{ localizePriority(t, ticket.priority) }}
        </dd>
      </template>

      <dt class="text-xs text-muted-foreground">{{ t('globals.terms.assignee') }}</dt>
      <dd class="min-w-0 text-right text-[12px] font-semibold">
        {{ assigneeName || t('globals.terms.unassigned') }}
      </dd>

      <dt class="text-xs text-muted-foreground">{{ t('globals.terms.createdAt') }}</dt>
      <dd class="min-w-0 whitespace-nowrap text-right text-[12px] font-semibold tabular-nums">
        {{ formatFullTimestamp(ticket.created_at, locale) }}
      </dd>

      <dt class="text-xs text-muted-foreground">{{ t('globals.terms.lastActivity') }}</dt>
      <dd class="min-w-0 whitespace-nowrap text-right text-[12px] font-semibold tabular-nums">
        {{ formatFullTimestamp(ticket.last_activity_at, locale) }}
      </dd>

      <template v-if="replyCount !== null">
        <dt class="text-xs text-muted-foreground">{{ t('globals.terms.reply', 2) }}</dt>
        <dd class="min-w-0 text-right text-[12px] font-semibold">{{ replyCount }}</dd>
      </template>

      <template v-if="unreadCount !== null">
        <dt class="text-xs text-muted-foreground">{{ t('portal.unread') }}</dt>
        <dd class="min-w-0 text-right text-[12px] font-semibold">{{ unreadCount }}</dd>
      </template>
    </dl>

    <Button v-if="ticket.csat_widget_url" as-child variant="outline" size="sm" class="mt-4 w-full">
      <a :href="ticket.csat_widget_url" target="_blank" rel="noopener noreferrer">
        {{ t('portal.rateTicket') }}
      </a>
    </Button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@shared-ui/components/ui/button'
import { formatFullTimestamp } from '@shared-ui/utils/datetime.js'
import { usePortalTicketsStore } from '@main/stores/portalTickets'
import { localizePriority } from '@main/utils/conversationLabels'
import { formatPersonName } from '@shared-ui/utils/string'
import { portalStatusLabel } from '@main/features/portal/statusClass.js'

const props = defineProps({
  ticket: { type: Object, required: true }
})

const { t, locale } = useI18n()
const portalTickets = usePortalTicketsStore()

const assigneeName = computed(() =>
  formatPersonName({
    first_name: props.ticket.assignee_first_name,
    last_name: props.ticket.assignee_last_name
  })
)
const listTicket = computed(() =>
  portalTickets.tickets.find(
    (item) => String(item.reference_number) === String(props.ticket.reference_number)
  )
)
const replyCount = computed(() => listTicket.value?.reply_count ?? null)
const unreadCount = computed(() => listTicket.value?.unread_count ?? null)
</script>
