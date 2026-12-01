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
      :aiProviders="aiProviders"
      :webhookUrl="webhookUrl"
    >
      <template #footer>
        <Button type="submit" :isLoading="formLoading">
          {{ isNewForm ? t('globals.messages.create') : t('globals.messages.save') }}
        </Button>
      </template>
    </IntegrationForm>
  </LoadingOverlay>
  <WebhookSetupDialog
    :open="showWebhookDialog"
    :provider="provider"
    :webhookUrl="createdWebhookUrl"
    :webhookSecret="createdWebhookSecret"
    @done="finishCreate"
  />
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import api from '@/api'
import IntegrationForm from '@/features/admin/integrations/IntegrationForm.vue'
import WebhookSetupDialog from '@/views/admin/integrations/WebhookSetupDialog.vue'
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
const webhookUrl = ref('')
const aiProviders = ref([])
const showWebhookDialog = ref(false)
const createdWebhookUrl = ref('')
const createdWebhookSecret = ref('')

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
  sla_warn_mode: 'fixed',
  redaction_enabled: true,
  redaction_terms: [],
  ai_redaction_enabled: false,
  ai_redaction_provider_id: 0,
  api_token: '',
  webhook_secret: '',
  base_url: '',
  projects: [],
  labels: [],
  trigger_tag: '',
  repositories: [],
  tls_insecure: false,
  ca_cert: '',
  baseline_on_first_run: true,
  sync_comments: true,
  tags: provider.value === 'github' ? ['GitHub'] : [],
  inbound_enabled: provider.value === 'github',
  outbound_enabled: provider.value === 'gitlab'
}

const form = useForm({
  validationSchema: toTypedSchema(
    createFormSchema(t, { provider: provider.value, isNew: isNewForm.value })
  ),
  // Hiding the fixed lead time in auto mode must not drop the fallback value.
  keepValuesOnUnmount: true,
  initialValues
})

const onSubmit = form.handleSubmit(async (values) => {
  try {
    formLoading.value = true
    const payload = buildIntegrationPayload(values, provider.value)
    if (props.id) {
      await api.updateIntegration(props.id, payload)
    } else {
      const resp = await api.createIntegration(payload)
      const created = resp.data.data
      createdWebhookUrl.value = created.webhook_url
      createdWebhookSecret.value = created.webhook_secret
      showWebhookDialog.value = true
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

const finishCreate = () => {
  showWebhookDialog.value = false
  router.push({ name: `${provider.value}-integration-list` })
}

const breadcrumbLinks = [
  { path: `${provider.value}-integration-list`, label: t('admin.integrations.list') },
  {
    path: '',
    label: isNewForm.value ? t('admin.integrations.new') : t('admin.integrations.edit')
  }
]

onMounted(async () => {
  try {
    const resp = await api.getAIProviders('completion')
    aiProviders.value = resp.data.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }

  if (!props.id) return

  try {
    isLoading.value = true
    const resp = await api.getIntegration(props.id)
    const integration = resp.data.data
    hasToken.value = integration.has_token
    webhookUrl.value = integration.webhook_url
    form.setValues(
      {
        ...integration,
        api_token: ''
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
