import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessageSquare } from 'lucide-vue-next'
import api from '@main/api'
import { portalStatusLabel } from '@main/features/portal/statusClass.js'
import { SECTIONS } from '../sections'

export const PORTAL_ENTITY_SEARCH_MIN_LENGTH = 2

const RESULT_LIMIT = 10

// Root-level search over the signed-in customer's own tickets.
export function usePortalEntitySearch() {
  const router = useRouter()
  const { t } = useI18n()

  const search = async (term) => {
    const response = await api.searchPortalTickets({ query: term, limit: RESULT_LIMIT })
    const tickets = response.data.data?.tickets || []
    return tickets.map((ticket) => ({
      id: `portal.search.ticket.${ticket.reference_number}`,
      label: ticket.subject || `#${ticket.reference_number}`,
      hint: `#${ticket.reference_number} · ${portalStatusLabel(t, ticket.status_key || ticket.status_class, ticket.status_label)}`,
      section: SECTIONS.TICKET_RESULTS,
      icon: MessageSquare,
      run: () =>
        router.push({
          name: 'portal-ticket',
          params: { number: ticket.reference_number }
        })
    }))
  }

  return { search }
}
