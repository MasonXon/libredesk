<template>
  <SidebarProvider
    :default-open="sidebarOpen"
    class="flex h-dvh w-full flex-col gap-0 bg-surface"
    @update:open="sidebarOpen = $event"
  >
    <header class="flex h-[60px] shrink-0 items-center gap-3 bg-surface px-4">
      <SidebarTrigger class="-ml-2 lg:hidden" />

      <router-link to="/portal" class="flex min-w-0 items-center gap-2.5">
        <img
          v-if="logoUrl && !logoFailed"
          :src="logoUrl"
          :alt="siteName"
          class="h-7 w-auto max-w-[160px] shrink-0 object-contain md:max-w-[200px]"
          @error="logoFailed = true"
        />
        <template v-else>
          <span
            class="grid size-7 shrink-0 place-items-center rounded-[7px] bg-primary font-mono text-[13px] font-medium text-primary-foreground"
            aria-hidden="true"
          >
            {{ brandInitials }}
          </span>
          <span class="truncate text-[15px] font-bold tracking-tight text-ink">{{ siteName }}</span>
        </template>
      </router-link>

      <div class="ml-auto flex shrink-0 items-center gap-1">
        <button
          type="button"
          class="grid size-9 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-surface-3 hover:text-ink"
          :aria-label="t('globals.terms.theme')"
          @click="toggleTheme"
        >
          <Sun v-if="isDark" class="size-[18px]" aria-hidden="true" />
          <Moon v-else class="size-[18px]" aria-hidden="true" />
        </button>

        <Button
          variant="outline"
          size="sm"
          class="hidden md:inline-flex"
          :disabled="loggingOut"
          @click="logout"
        >
          {{ label('navigation.logout', 'Sign out') }}
        </Button>
      </div>
    </header>

    <div class="flex min-h-0 flex-1 overflow-hidden bg-surface">
      <aside v-if="!isMobile" class="flex h-full w-[204px] shrink-0 flex-col bg-surface">
        <div class="min-h-0 flex-1 overflow-y-auto px-2 py-3">
          <nav class="flex flex-col gap-1" :aria-label="label('portal.navigation', 'Portal navigation')">
            <p class="app-nav-label">{{ label('globals.terms.workspace', 'Workspace') }}</p>

            <router-link
              v-for="item in navItems"
              :key="item.key"
              :to="item.to"
              class="app-nav-item"
              :aria-current="item.isActive ? 'page' : undefined"
            >
              <component :is="item.icon" class="size-[18px] shrink-0" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
            </router-link>
          </nav>
        </div>

        <div class="shrink-0 border-t border-border px-2 py-2">
          <div class="flex items-center gap-2 text-xs text-muted-foreground">
            <span class="min-w-0 flex-1 truncate" :title="portal.email">{{ portal.email }}</span>
            <button
              type="button"
              class="grid size-7 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-surface-3 hover:text-ink"
              :aria-label="label('navigation.logout', 'Sign out')"
              :disabled="loggingOut"
              @click="logout"
            >
              <LogOut class="size-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      </aside>

      <main class="min-w-0 flex-1 overflow-hidden bg-surface">
        <div class="flex h-full min-h-0 flex-col overflow-hidden rounded-xl bg-canvas">
          <div class="min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6">
            <div class="mx-auto w-full max-w-5xl">
              <RouterView />
            </div>
          </div>
        </div>
      </main>
    </div>

    <Sidebar v-if="isMobile" collapsible="offcanvas">
      <div class="flex h-full flex-col bg-surface text-foreground">
        <div class="flex h-14 shrink-0 items-center border-b border-border px-4">
          <img
            v-if="logoUrl && !logoFailed"
            :src="logoUrl"
            :alt="siteName"
            class="h-8 w-auto max-w-[180px] object-contain"
            @error="logoFailed = true"
          />
          <span v-else class="text-[15px] font-bold tracking-tight text-ink">{{ siteName }}</span>
        </div>
        <div class="min-h-0 flex-1 overflow-y-auto px-2 py-3">
          <nav class="flex flex-col gap-1" :aria-label="label('portal.navigation', 'Portal navigation')">
            <p class="app-nav-label">{{ label('globals.terms.workspace', 'Workspace') }}</p>
            <router-link
              v-for="item in navItems"
              :key="item.key"
              :to="item.to"
              class="app-nav-item"
              :aria-current="item.isActive ? 'page' : undefined"
            >
              <component :is="item.icon" class="size-[18px] shrink-0" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
            </router-link>
          </nav>
        </div>
        <div class="shrink-0 border-t border-border p-2">
          <Button variant="outline" class="w-full" :disabled="loggingOut" @click="logout">
            {{ label('navigation.logout', 'Sign out') }}
          </Button>
        </div>
      </div>
    </Sidebar>
  </SidebarProvider>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { useColorMode, useStorage } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { LogOut, Moon, Plus, Sun, Ticket } from 'lucide-vue-next'
import { useIsMobile } from '@shared-ui/composables'
import {
  Sidebar,
  SidebarProvider,
  SidebarTrigger
} from '@shared-ui/components/ui/sidebar'
import { Button } from '@shared-ui/components/ui/button'
import { resolveBrandName } from '@shared-ui/utils/brand'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { usePortalStore } from '@main/stores/portal'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const label = (key, fallback) => {
  // Plural messages make te() return false, so resolve with a count.
  const translated = t(key, 1)
  return translated && translated !== key ? translated : fallback
}
const appSettingsStore = useAppSettingsStore()
const portal = usePortalStore()
const isMobile = useIsMobile()
const colorMode = useColorMode()
const sidebarOpen = useStorage('portalSidebarOpen', true)
const loggingOut = ref(false)
const logoFailed = ref(false)

const siteName = computed(
  () =>
    appSettingsStore.public_config?.['app.site_name'] ||
    resolveBrandName(appSettingsStore.public_config) ||
    'Support'
)
const logoUrl = computed(() => appSettingsStore.public_config?.['app.logo_url'] || '')
const isDark = computed(() => colorMode.state.value === 'dark')

const brandInitials = computed(() => {
  const words = siteName.value
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .split(/[\s_-]+/)
    .filter(Boolean)
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase()
  return words.slice(0, 2).map((word) => word[0].toUpperCase()).join('')
})

const navItems = computed(() => {
  const items = [
    {
      key: 'tickets',
      label: label('globals.terms.myTicket', 'My tickets'),
      to: '/portal',
      icon: Ticket,
      isActive: route.name === 'portal-tickets' || route.name === 'portal-ticket'
    }
  ]
  if (portal.config?.can_create) {
    items.push({
      key: 'new-ticket',
      label: label('globals.messages.newTicket', 'New ticket'),
      to: '/portal/tickets/new',
      icon: Plus,
      isActive: route.name === 'portal-new-ticket'
    })
  }
  return items
})

const toggleTheme = () => {
  colorMode.store.value = isDark.value ? 'light' : 'dark'
}

onMounted(async () => {
  await Promise.all([
    portal.fetchSession(),
    portal.fetchConfig().catch(() => null)
  ])
})

const logout = async () => {
  loggingOut.value = true
  await portal.logout()
  router.push('/portal/login')
}
</script>
