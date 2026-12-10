<template>
  <div class="h-screen overflow-y-auto overscroll-contain bg-secondary">
    <div class="flex min-h-full flex-col">
      <main class="flex flex-1 items-start justify-center px-4 pb-10 pt-[15vh] sm:px-6">
        <div class="auth-content w-full max-w-sm origin-top animate-swing-in">
          <slot />
        </div>
      </main>
      <footer class="flex flex-col items-center gap-2 px-4 pb-6">
        <div
          v-if="loginFooter"
          class="text-center text-xs font-normal text-muted-foreground [&_a]:no-underline"
          v-html="loginFooter"
        />
        <LegalLinks />
      </footer>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useAppSettingsStore } from '@/stores/appSettings'
import LegalLinks from '@shared-ui/components/LegalLinks.vue'

const appSettingsStore = useAppSettingsStore()
const loginFooter = computed(() => appSettingsStore.public_config?.['app.login_footer'] || '')
</script>

<style scoped>
.auth-content > :deep(*) {
  border-radius: calc(var(--radius) + 0.25rem);
}
</style>
