<template>
  <div class="min-w-0">
    <LoadingOverlay :loading="isLoading">
      <GeneralSettingForm />
    </LoadingOverlay>
  </div>
</template>

<script setup>
defineOptions({ name: 'AdminGeneral' })

import { ref, onMounted } from 'vue'
import LoadingOverlay from '@/components/layout/LoadingOverlay.vue'
import GeneralSettingForm from '@/features/admin/general/GeneralSettingForm.vue'
import { useAppSettingsStore } from '@/stores/appSettings'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const isLoading = ref(false)
const settingsStore = useAppSettingsStore()
const emitter = useEmitter()

onMounted(async () => {
  isLoading.value = true
  try {
    await settingsStore.fetchSettings('general')
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
})
</script>
