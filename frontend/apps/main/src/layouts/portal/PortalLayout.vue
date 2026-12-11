<template>
  <div class="min-h-screen bg-secondary">
    <header class="border-b border-border bg-card">
      <div class="mx-auto flex max-w-4xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <router-link to="/portal" class="flex min-w-0 items-center gap-2">
          <img
            v-if="logoUrl && !logoFailed"
            :src="logoUrl"
            alt=""
            class="h-6 w-auto max-w-[110px] object-contain"
            @error="logoFailed = true"
          />
          <span class="truncate text-base font-semibold text-ink">{{ siteName }}</span>
        </router-link>

        <nav class="flex items-center gap-3 text-sm">
          <router-link
            to="/portal"
            class="text-muted-foreground transition-colors hover:text-foreground"
            active-class="text-foreground font-medium"
          >
            {{ label('globals.terms.myTicket', 'My tickets') }}
          </router-link>
          <router-link
            v-if="portal.config?.can_create"
            to="/portal/tickets/new"
            class="text-muted-foreground transition-colors hover:text-foreground"
            active-class="text-foreground font-medium"
          >
            {{ label('globals.messages.newTicket', 'New ticket') }}
          </router-link>
          <span v-if="portal.email" class="hidden text-muted-foreground sm:inline">
            {{ portal.email }}
          </span>
          <Button variant="outline" size="sm" :disabled="loggingOut" @click="logout">
            {{ label('auth.logout', 'Sign out') }}
          </Button>
        </nav>
      </div>
    </header>

    <main class="mx-auto max-w-4xl px-4 py-6 sm:px-6">
      <RouterView />
    </main>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Button } from '@shared-ui/components/ui/button'
import { resolveBrandName } from '@shared-ui/utils/brand'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { usePortalStore } from '@main/stores/portal'

const router = useRouter()
const { t, te } = useI18n()
const label = (key, fallback) => (te(key) ? t(key) : fallback)
const appSettingsStore = useAppSettingsStore()
const portal = usePortalStore()
const loggingOut = ref(false)
const logoFailed = ref(false)

const siteName = computed(
  () =>
    appSettingsStore.public_config?.['app.site_name'] ||
    resolveBrandName(appSettingsStore.public_config) ||
    'Support'
)
const logoUrl = computed(() => appSettingsStore.public_config?.['app.logo_url'] || '')

watch(logoUrl, () => {
  logoFailed.value = false
})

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
