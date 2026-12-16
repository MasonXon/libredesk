<template>
  <div
    v-if="visible"
    class="border-b border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-900"
  >
    {{ $t('account.twoFactorGraceNotice', { hours }) }}
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { usePortalStore } from '@main/stores/portal'

const route = useRoute()
const router = useRouter()
const portalStore = usePortalStore()
const now = ref(Date.now())
let timer = null

const remainingMs = computed(() => Number(portalStore.twoFactorDeadline) * 1000 - now.value)
const hours = computed(() => Math.max(1, Math.ceil(remainingMs.value / 3600000)))
const setupPath = computed(() => (portalStore.isContact ? '/portal/account/profile' : '/account/profile'))
const isSetupPage = computed(() => route.path === setupPath.value && route.query.setup2fa === '1')
const visible = computed(() => remainingMs.value > 0 && !isSetupPage.value)

const tick = () => {
  now.value = Date.now()
  if (!portalStore.twoFactorDeadline || now.value < portalStore.twoFactorDeadline * 1000) return
  portalStore.clearTwoFactorDeadline()
  if (isSetupPage.value) return
  const query = new URLSearchParams({ setup2fa: '1' })
  if (route.fullPath) query.set('next', route.fullPath)
  router.push(`${setupPath.value}?${query.toString()}`)
}

onMounted(() => {
  tick()
  timer = window.setInterval(tick, 30000)
})

onUnmounted(() => {
  window.clearInterval(timer)
})
</script>
