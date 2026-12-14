import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CircleUser, Inbox, Plus, SlidersHorizontal } from 'lucide-vue-next'
import { usePortalStore } from '@main/stores/portal'
import { SECTIONS } from '../sections'

// The customer palette only reaches portal routes and never agent data.
export function usePortalCommands() {
  const router = useRouter()
  const { t } = useI18n()
  const portalStore = usePortalStore()

  const goTo = (route) => () => router.push(route)

  return computed(() => {
    const commands = [
      {
        id: 'portal.goto.tickets',
        label: t('globals.terms.myTicket', 2),
        keywords: [t('globals.terms.inbox', 2)],
        section: SECTIONS.GOTO,
        icon: Inbox,
        run: goTo({ name: 'portal-tickets' })
      },
      {
        id: 'portal.goto.account',
        label: t('globals.terms.profile', 1),
        hint: t('globals.terms.account', 1),
        keywords: [t('globals.terms.account', 1)],
        section: SECTIONS.ACCOUNT,
        icon: CircleUser,
        run: goTo({ name: 'portal-account-profile' })
      },
      {
        id: 'portal.goto.preferences',
        label: t('globals.terms.preferences'),
        hint: t('globals.terms.account', 1),
        keywords: [t('globals.terms.account', 1)],
        section: SECTIONS.ACCOUNT,
        icon: SlidersHorizontal,
        run: goTo({ name: 'portal-account-preferences' })
      }
    ]
    if (portalStore.config?.can_create) {
      commands.splice(1, 0, {
        id: 'portal.goto.new-ticket',
        label: t('globals.messages.newTicket'),
        keywords: [t('globals.terms.ticketForm', 1)],
        section: SECTIONS.CREATE,
        icon: Plus,
        run: goTo({ name: 'portal-new-ticket' })
      })
    }
    return commands
  })
}
