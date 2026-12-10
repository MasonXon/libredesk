<template>
  <div class="h-screen overflow-y-auto overscroll-contain bg-secondary">
    <div class="flex min-h-full flex-col">
      <main class="flex flex-1 items-start justify-center px-4 pb-10 pt-[15vh] sm:px-6">
        <div class="auth-content w-full max-w-sm origin-top animate-swing-in">
          <slot />
        </div>
      </main>
      <footer class="flex flex-col items-center gap-2 px-4 pb-6">
        <PoweredBy v-if="loginFooter.show" :brand-name="brandName" :label="loginFooter.text" :href="loginFooter.url" />
        <LegalLinks />
      </footer>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useAppSettingsStore } from '@/stores/appSettings'
import PoweredBy from '@shared-ui/components/PoweredBy.vue'
import LegalLinks from '@shared-ui/components/LegalLinks.vue'

const appSettingsStore = useAppSettingsStore()
const brandName = computed(
  () =>
    appSettingsStore.public_config?.['app.brand_name'] ||
    appSettingsStore.public_config?.['app.site_name'] ||
    ''
)
const loginFooter = computed(() => ({
  show: appSettingsStore.public_config?.['app.login_footer_show'] !== false,
  text: appSettingsStore.public_config?.['app.login_footer_text'] || '',
  url: appSettingsStore.public_config?.['app.login_footer_url'] || ''
}))
</script>

<style scoped>
.auth-content > :deep(*) {
  border-radius: calc(var(--radius) + 0.25rem);
}
</style>
