<template>
  <aside
    class="flex h-full shrink-0 flex-col bg-surface transition-[width] duration-200"
    :class="collapsed ? 'w-12' : 'w-[204px]'"
  >
    <div class="min-h-0 flex-1 overflow-y-auto px-2 py-3">
      <PrimaryNavItems :collapsed="collapsed" />
      <SidebarSectionNav
        v-if="showSectionNav"
        :collapsed="collapsed"
        class="mt-4 border-t border-border pt-3"
      />
    </div>

    <div class="shrink-0 border-t border-border px-2 py-2">
      <div
        class="flex items-center gap-2 text-xs text-muted-foreground"
        :class="collapsed && 'flex-col gap-1.5'"
      >
        <span
          v-if="!isPortal"
          class="size-[7px] shrink-0 rounded-full"
          :class="isOnline ? 'bg-success' : 'bg-border-strong'"
          aria-hidden="true"
        />
        <template v-if="!collapsed">
          <span v-if="!isPortal" class="truncate">{{ availabilityLabel }}</span>
          <span v-if="appVersion" class="ml-auto font-mono text-[11px] text-ink-soft">
            {{ appVersion }}
          </span>
        </template>
        <button
          type="button"
          class="grid size-6 shrink-0 place-items-center rounded-md text-muted-foreground hover:bg-surface-3 hover:text-ink"
          :class="!collapsed && 'ml-1'"
          :aria-label="t(collapsed ? 'globals.terms.expand' : 'globals.terms.collapse')"
          @click="toggleSidebar"
        >
          <ChevronRight v-if="collapsed" class="size-4" aria-hidden="true" />
          <ChevronLeft v-else class="size-4" aria-hidden="true" />
        </button>
      </div>
    </div>
  </aside>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { useSidebar } from '@shared-ui/components/ui/sidebar'
import PrimaryNavItems from './PrimaryNavItems.vue'
import SidebarSectionNav from './SidebarSectionNav.vue'
import { useUserStore } from '@main/stores/user'
import { usePortalStore } from '@main/stores/portal'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { isAccountPath, isPortalAccountPath } from '@main/constants/navigation'

const { t } = useI18n()
const route = useRoute()
const { state, toggleSidebar } = useSidebar()
const userStore = useUserStore()
const portalStore = usePortalStore()
const appSettingsStore = useAppSettingsStore()

const isPortal = computed(() => portalStore.isContact)
const collapsed = computed(() => state.value === 'collapsed')
const isAdminRoute = computed(() => route.path.startsWith('/admin'))
const isAccountRoute = computed(() => isAccountPath(route.path))
const isPortalAccountRoute = computed(() => isPortalAccountPath(route.path))
const showSectionNav = computed(() => {
  if (isAdminRoute.value) return false
  if (isPortal.value) return isPortalAccountRoute.value
  return !collapsed.value || isAccountRoute.value
})
const isOnline = computed(() => userStore.user.availability_status === 'online')
const appVersion = computed(() => appSettingsStore.settings['app.version'] || '')

const availabilityLabel = computed(() => {
  if (userStore.user.availability_status === 'offline') return t('globals.terms.offline')
  if (isOnline.value) return t('globals.terms.online')
  return t('globals.terms.away')
})
</script>
