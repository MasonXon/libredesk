<template>
  <div class="min-w-0">
      <LoadingOverlay :loading="isLoading">
        <GeneralSettingForm
          :submitForm="submitForm"
          :initial-values="initialValues"
          :available-languages="availableLanguages"
        />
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
import api from '@/api'

const initialValues = ref({})
const availableLanguages = ref([])
const isLoading = ref(false)
const settingsStore = useAppSettingsStore()
const emitter = useEmitter()

onMounted(async () => {
  isLoading.value = true
  try {
    const [settings, langsResp] = await Promise.all([
      settingsStore.fetchSettings('general'),
      api.getAvailableLanguages()
    ])
    if (settings === undefined) throw new Error('Failed to load general settings')
    availableLanguages.value = langsResp.data.data
    const data = settingsStore.settings
    initialValues.value = Object.keys(data).reduce((acc, key) => {
      // Remove 'app.' prefix
      const newKey = key.replace(/^app\./, '')
      acc[newKey] = data[key]
      return acc
    }, {})
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
})

const submitForm = async (values) => {
  // Prepend keys with `app.`
  const updatedValues = Object.fromEntries(
    Object.entries(values).map(([key, value]) => [`app.${key}`, value])
  )
  await api.updateSettings('general', updatedValues)
  await settingsStore.fetchSettings('general')
  await settingsStore.fetchPublicConfig()
}
</script>
