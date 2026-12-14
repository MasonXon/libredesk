<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageTitleBar
      :title="label('globals.terms.myTicket', 'My tickets')"
      :description="label('portal.ticketsSubtitle', 'Track the tickets you raised with support.')"
      :stats="stats"
      :action-label="portal.config?.can_create ? label('globals.messages.newTicket', 'New ticket') : ''"
      :action-icon="Plus"
      @action="router.push('/portal/tickets/new')"
    />
    <div class="min-h-0 flex-1 overflow-y-auto px-2.5 pb-2.5">
      <section class="space-y-4">
        <div class="flex justify-end">
          <select
            v-model="statusFilter"
            class="h-9 rounded-md border border-input bg-background px-3 text-sm"
            :aria-label="label('globals.terms.status', 'Status')"
            @change="load(1)"
          >
            <option value="">{{ label('globals.messages.all', 'All') }}</option>
            <option value="open">{{ label('globals.terms.inProgress', 'In progress') }}</option>
            <option value="resolved">{{ label('globals.terms.resolved', 'Resolved') }}</option>
          </select>
        </div>

    <Error v-if="errorMessage" :errorMessage="errorMessage" :border="true" />

    <div v-if="loading" class="flex justify-center py-10">
      <Spinner />
    </div>

    <div v-else-if="!tickets.length" class="rounded-lg border border-border bg-card p-8 text-center text-sm text-muted-foreground">
      {{ label('portal.noTickets', "You haven't raised any tickets yet.") }}
    </div>

    <div v-else class="space-y-2">
      <router-link
        v-for="ticket in tickets"
        :key="ticket.reference_number"
        :to="`/portal/tickets/${ticket.reference_number}`"
        class="block rounded-lg border border-border bg-card p-4 transition-colors hover:border-foreground/20"
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0">
            <p class="truncate font-medium text-ink">{{ ticket.subject }}</p>
            <p class="mt-1 text-xs text-muted-foreground">
              #{{ ticket.reference_number }} · {{ formatDate(ticket.created_at) }}
            </p>
          </div>
          <span :class="statusClass(ticket.status_class)" class="inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium">
            {{ ticket.status_label }}
          </span>
        </div>
        <div class="mt-2 flex items-center gap-3 text-xs text-muted-foreground">
          <span>{{ formatDate(ticket.last_activity_at) }}</span>
          <span v-if="ticket.unread_count > 0" class="font-medium text-ink">
            {{ t('globals.messages.unreadCount', { count: ticket.unread_count }) }}
          </span>
        </div>
      </router-link>
    </div>

    <div v-if="totalPages > 1" class="flex items-center justify-between">
      <Button variant="outline" size="sm" :disabled="page <= 1" @click="load(page - 1)">
        {{ label('globals.messages.previousPage', 'Previous') }}
      </Button>
      <span class="text-sm text-muted-foreground">{{ page }} / {{ totalPages }}</span>
      <Button variant="outline" size="sm" :disabled="page >= totalPages" @click="load(page + 1)">
        {{ label('globals.messages.nextPage', 'Next') }}
      </Button>
    </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Plus } from 'lucide-vue-next'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Spinner } from '@shared-ui/components/ui/spinner'
import PageTitleBar from '@main/components/layout/PageTitleBar.vue'
import { usePortalStore } from '@main/stores/portal'

const router = useRouter()
const { t } = useI18n()
const label = (key, fallback) => {
  const translated = t(key, 1)
  return translated && translated !== key ? translated : fallback
}
const portal = usePortalStore()

const tickets = ref([])
const loading = ref(true)
const errorMessage = ref('')
const statusFilter = ref('')
const page = ref(1)
const total = ref(0)
const totalPages = ref(1)
const stats = computed(() =>
  total.value > 0 ? [{ label: label('globals.terms.myTicket', 'Tickets'), value: total.value }] : []
)

const load = async (nextPage = 1) => {
  loading.value = true
  errorMessage.value = ''
  try {
    await portal.fetchConfig().catch(() => null)
    const response = await api.getPortalTickets({ status: statusFilter.value, page: nextPage })
    const data = response?.data?.data || {}
    tickets.value = data.tickets || []
    total.value = data.total || 0
    page.value = data.page || nextPage
    totalPages.value = data.total_pages || 1
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    loading.value = false
  }
}

const formatDate = (value) => {
  if (!value) return ''
  return new Date(value).toLocaleString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
  })
}

const statusClass = (status) => {
  if (status === 'resolved') return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
  if (status === 'waiting') return 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
  return 'bg-blue-50 text-blue-700 dark:bg-blue-950 dark:text-blue-300'
}

onMounted(() => load(1))
</script>
