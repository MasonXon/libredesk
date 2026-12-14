<template>
  <header class="flex h-[60px] shrink-0 items-center gap-3 bg-surface px-4">
    <SidebarTrigger class="-ml-2 lg:hidden" />

    <router-link
      :to="isPortal ? { name: 'portal-tickets' } : { name: 'inboxes' }"
      class="flex min-w-0 items-center gap-2.5"
    >
      <img
        v-if="logoUrl"
        :src="logoUrl"
        :alt="brandName"
        class="h-7 w-auto max-w-[160px] shrink-0 object-contain md:max-w-[200px]"
      />
      <template v-else>
        <span
          class="grid size-7 shrink-0 place-items-center rounded-[7px] bg-primary font-mono text-[13px] font-medium text-primary-foreground"
          aria-hidden="true"
        >
          {{ brandInitials }}
        </span>
        <span class="truncate text-[15px] font-bold tracking-tight text-ink">{{ brandName }}</span>
      </template>
    </router-link>

    <span v-if="workspaceName" class="hidden h-[22px] w-px bg-border md:block" aria-hidden="true" />

    <span
      v-if="workspaceName"
      class="hidden items-center gap-2 rounded-md border border-border px-2.5 py-1 text-[13px] font-semibold text-ink-soft md:inline-flex"
    >
      <span class="size-[7px] rounded-full bg-primary" aria-hidden="true" />
      {{ workspaceName }}
    </span>

    <button
      type="button"
      class="ml-4 hidden h-8 w-[240px] shrink-0 items-center gap-2 rounded-md border border-border bg-surface-2 px-3 text-left text-[13px] text-muted-foreground transition-colors hover:border-border-strong hover:bg-surface md:flex lg:w-[320px] xl:w-[360px]"
      :aria-label="searchLabel"
      @click="openSearch"
    >
      <Search class="size-4 shrink-0" aria-hidden="true" />
      <span class="truncate">{{ searchLabel }}</span>
      <kbd class="ml-auto rounded border border-border bg-surface px-1.5 py-0.5 font-mono text-xs">
        ⌘K
      </kbd>
    </button>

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

      <NotificationBell v-if="!isPortal" compact />
      <SidebarNavUser compact />
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useColorMode } from '@vueuse/core'
import { Moon, Search, Sun } from 'lucide-vue-next'
import { SidebarTrigger } from '@shared-ui/components/ui/sidebar'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { usePortalStore } from '@main/stores/portal'
import { useCommandPalette } from '@main/features/command/useCommandPalette'
import NotificationBell from '@main/components/sidebar/NotificationBell.vue'
import SidebarNavUser from '@main/components/sidebar/SidebarNavUser.vue'

const { t } = useI18n()
const appSettingsStore = useAppSettingsStore()
const portalStore = usePortalStore()
const isPortal = computed(() => portalStore.isContact)
const searchLabel = computed(() =>
  isPortal.value ? t('portal.searchPlaceholder') : t('conversation.search')
)
const palette = useCommandPalette()
const colorMode = useColorMode()

const props = defineProps({
  brandName: { type: String, required: true }
})

const workspaceName = computed(() => appSettingsStore.public_config['app.site_name'] || '')
const logoUrl = computed(() => appSettingsStore.public_config['app.logo_url'] || '')
const isDark = computed(() => colorMode.state.value === 'dark')

const brandInitials = computed(() => {
  const words = props.brandName
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .split(/[\s_-]+/)
    .filter(Boolean)
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase()
  return words.slice(0, 2).map((word) => word[0].toUpperCase()).join('')
})

const openSearch = () => palette.openPalette()

const toggleTheme = () => {
  colorMode.store.value = isDark.value ? 'light' : 'dark'
}
</script>
