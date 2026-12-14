<template>
  <router-link
    :to="`/portal/tickets/${ticket.reference_number}`"
    :aria-current="current ? 'page' : undefined"
    class="group relative grid h-16 cursor-pointer grid-cols-[30px_minmax(0,1fr)_7px] items-start gap-[9px] px-[11px] pt-3 transition-colors duration-140 focus-visible:z-10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
    :class="{
      'bg-primary-soft': current,
      'can-hover:hover:bg-surface-2': !current
    }"
  >
    <span
      class="grid size-7 place-items-center rounded-[7px] font-mono text-[12px] font-medium leading-none"
      :class="current ? 'bg-primary text-primary-foreground' : 'bg-surface-3 text-ink-soft'"
    >
      {{ avatarLabel }}
    </span>

    <div class="min-w-0">
      <div class="flex min-w-0 items-center justify-between gap-2">
        <p
          class="min-w-0 flex-1 truncate text-[13px] font-semibold leading-5"
          :class="current ? 'text-primary-hover' : 'text-ink'"
          :title="ticket.subject"
        >
          {{ ticket.subject }}
        </p>
        <span
          class="inline-flex min-h-5 max-w-[96px] shrink-0 items-center justify-center truncate rounded-xl px-[7px] text-[11px] font-semibold leading-5"
          :class="portalTicketStatusClass(ticket.status_class)"
        >
          {{ ticket.status_label }}
        </span>
      </div>

      <div class="mt-[3px] flex min-w-0 items-center gap-1.5">
        <p
          class="min-w-0 flex-1 truncate text-xs leading-[1.5]"
          :class="isUnread ? 'font-medium text-ink-soft' : 'text-muted-foreground'"
        >
          #{{ ticket.reference_number }} ·
          {{ formatMessageTimestamp(ticket.last_activity_at, locale) }}
        </p>
        <span
          v-if="isUnread"
          class="inline-flex min-w-4 shrink-0 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-semibold leading-4 text-primary-foreground"
        >
          {{ unreadLabel }}
        </span>
      </div>
    </div>

    <span
      class="mt-[9px] size-[7px] rounded-full"
      :class="isUnread ? 'bg-primary' : 'bg-border-strong'"
      aria-hidden="true"
    />
  </router-link>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatMessageTimestamp } from '@shared-ui/utils/datetime.js'
import { portalTicketStatusClass } from '@main/features/portal/statusClass.js'

const props = defineProps({
  ticket: { type: Object, required: true },
  current: { type: Boolean, default: false }
})

const { locale } = useI18n()

const isUnread = computed(() => props.ticket.unread_count > 0)
const unreadLabel = computed(() =>
  props.ticket.unread_count > 9 ? '9+' : props.ticket.unread_count
)

const avatarLabel = computed(() => {
  const reference = String(props.ticket.reference_number || '')
  if (reference) return `#${reference.slice(-2)}`
  return (props.ticket.subject || '').trim().charAt(0).toUpperCase() || '#'
})
</script>
