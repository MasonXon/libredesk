<template>
  <div class="mb-5">
    <CustomBreadcrumb :links="breadcrumbLinks" />
  </div>
  <LoadingOverlay :loading="isLoading">
    <IntegrationForm
      @submit.prevent="onSubmit"
      :form="form"
      :provider="provider"
      :isNewForm="isNewForm"
      :hasToken="hasToken"
      :hasAIKey="hasAIKey"
      :webhookUrl="webhookUrl"
    >
      <template #footer>
        <Button type="submit" :isLoading="formLoading">
          {{ isNewForm ? t('globals.messages.create') : t('globals.messages.save') }}
        </Button>
      </template>
    </IntegrationForm>
  </LoadingOverlay>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import api from '@/api'
import IntegrationForm from '@/features/admin/integrations/IntegrationForm.vue'
import {
  buildIntegrationPayload,
  createFormSchema
} from '@/features/admin/integrations/formSchema.js'
import LoadingOverlay from '@/components/layout/LoadingOverlay.vue'
import { CustomBreadcrumb } from '@shared-ui/components/ui/breadcrumb'
import { Button } from '@shared-ui/components/ui/button'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import { useEmitter } from '@/composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const emitter = useEmitter()
const provider = computed(() => route.meta.provider)
const isLoading = ref(false)
const formLoading = ref(false)
const hasToken = ref(false)
const hasAIKey = ref(false)
const webhookUrl = ref('')

const props = defineProps({
  id: {
    type: String,
    required: false
  }
})

const isNewForm = computed(() => !props.id)

const initialValues = {
  name: '',
  enabled: true,
  sync_interval: '60s',
  inbox_id: 0,
  mail_customer: true,
  close_on_close: false,
  closed_status: 'Closed',
  sla_warn_before: '30m',
  redaction_enabled: true,
  redaction_terms: [],
  ai_redaction_enabled: false,
  ai_redaction_url: '',
  ai_redaction_key: '',
  ai_redaction_model: '',
  api_token: '',
  webhook_secret: '',
  base_url: '',
  project: '',
  labels: [],
  trigger_tag: '',
  repositories: [],
  tls_insecure: false,
  ca_cert: '',
  baseline_on_first_run: provider.value === 'github',
  sync_comments: provider.value === 'github',
  tags: provider.value === 'github' ? ['GitHub'] : []
}

const form = useForm({
  validationSchema: toTypedSchema(
    createFormSchema(t, { provider: provider.value, isNew: isNewForm.value })
  ),
  initialValues
})

const onSubmit = form.handleSubmit(async (values) => {
  try {
    formLoading.value = true
    const payload = buildIntegrationPayload(values, provider.value)
    if (props.id) {
      await api.updateIntegration(props.id, payload)
    } else {
      await api.createIntegration(payload)
      router.push({ name: `${provider.value}-integration-list` })
    }
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'success',
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    formLoading.value = false
  }
})

const breadcrumbLinks = [
  { path: `${provider.value}-integration-list`, label: t('admin.integrations.list') },
  {
    path: '',
    label: isNewForm.value ? t('admin.integrations.new') : t('admin.integrations.edit')
  }
]

onMounted(async () => {
  if (!props.id) return

  try {
    isLoading.value = true
    const resp = await api.getIntegration(props.id)
    const integration = resp.data.data
    hasToken.value = integration.has_token
    hasAIKey.value = integration.has_ai_redaction_key
    webhookUrl.value = integration.webhook_url
    form.setValues(
      {
        ...integration,
        api_token: '',
        ai_redaction_key: ''
      },
      false
    )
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
