<template>
  <div class="general-settings min-w-0">
    <LoadingOverlay :loading="isLoading">
      <div class="grid min-w-0 gap-6">
        <GeneralSettingForm
          ref="generalFormRef"
          :submitForm="submitForm"
          :initial-values="generalInitialValues"
          :available-languages="availableLanguages"
          hide-actions
          :show-toast="false"
          @submit-request="saveForms"
        />
        <Force2FASettingForm
          ref="force2FAFormRef"
          :initial-values="initialValues"
          :submit-form="submitForce2FA"
          hide-actions
          :show-toast="false"
          @submit-request="saveForms"
        />
        <div class="flex justify-end gap-2">
          <Button type="button" variant="outline" :disabled="isSaving" @click="resetForms">
            {{ t('globals.messages.cancel') }}
          </Button>
          <Button type="button" data-testid="general-save" :isLoading="isSaving" @click="saveForms">
            {{ t('globals.messages.save') }}
          </Button>
        </div>
      </div>
    </LoadingOverlay>
  </div>
</template>

<script setup>
defineOptions({ name: 'AdminGeneral' })

import { computed, ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@shared-ui/components/ui/button/index.js'
import LoadingOverlay from '@/components/layout/LoadingOverlay.vue'
import GeneralSettingForm from '@/features/admin/general/GeneralSettingForm.vue'
import Force2FASettingForm from '@/features/admin/general/Force2FASettingForm.vue'
import { buildGeneralPayload } from '@/features/admin/general/generalPayload.js'
import { toForce2FAOverrides } from '@/features/admin/general/force2fa.js'
import { useAppSettingsStore } from '@/stores/appSettings'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import api from '@/api'

const { t } = useI18n()
const generalFormRef = ref(null)
const force2FAFormRef = ref(null)
const isSaving = ref(false)
const initialValues = ref({})
const availableLanguages = ref([])
const isLoading = ref(false)
const settingsStore = useAppSettingsStore()
const emitter = useEmitter()
const generalInitialValues = computed(() =>
  Object.fromEntries(
    Object.entries(initialValues.value).filter(([key]) => !key.startsWith('force_2fa_'))
  )
)

onMounted(async () => {
  isLoading.value = true
  try {
    const [settings, langsResp] = await Promise.all([
      settingsStore.fetchSettings('general'),
      api.getAvailableLanguages()
    ])
    if (settings === undefined) throw new Error('Failed to load general settings')
    availableLanguages.value = langsResp.data.data
    await refreshSettings()
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
})

const refreshSettings = async () => {
  const data = settingsStore.settings
  if (!data || Object.keys(data).length === 0) {
    throw new Error('Failed to load general settings')
  }
  initialValues.value = Object.keys(data).reduce((acc, key) => {
    acc[key.replace(/^app\./, '')] = data[key]
    return acc
  }, {})
}

const submitForm = async (values) => {
  // Prepend keys with `app.`
  const updatedValues = Object.fromEntries(
    Object.entries(values).map(([key, value]) => [`app.${key}`, value])
  )
  await api.updateSettings('general', updatedValues)
  await settingsStore.fetchSettings('general')
  await refreshSettings()
  await settingsStore.fetchPublicConfig()
}

const submitForce2FA = async (state) => {
  const payload = buildGeneralPayload(
    settingsStore.settings,
    toForce2FAOverrides(state)
  )
  if (!payload) throw new Error('Failed to load general settings')

  await api.updateSettings('general', payload)
  await settingsStore.fetchSettings('general')
  await refreshSettings()
  await settingsStore.fetchPublicConfig()
}

const resetForms = () => {
  generalFormRef.value?.reset()
  force2FAFormRef.value?.reset()
}

const saveForms = async () => {
  if (isSaving.value || !generalFormRef.value || !force2FAFormRef.value) return

  isSaving.value = true
  try {
    const [generalValidation, force2FAValidation] = await Promise.all([
      generalFormRef.value.validate(),
      force2FAFormRef.value.validate()
    ])
    if (!generalValidation.valid || !force2FAValidation.valid) return

    if (!(await generalFormRef.value.submit())) return
    if (!(await force2FAFormRef.value.submit())) return

    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } finally {
    isSaving.value = false
  }
}
</script>

<style scoped>
.general-settings :deep(.settings-form) {
  gap: 20px;
}

.general-settings :deep(.settings-card) {
  border: 0;
  border-radius: 0;
  background: transparent;
  padding: 0;
}

.general-settings :deep(.settings-form) > .settings-card + .settings-card {
  border-top: 1px solid hsl(var(--border));
  padding-top: 20px;
}
</style>
