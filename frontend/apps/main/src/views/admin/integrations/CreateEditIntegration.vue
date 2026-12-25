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
      :defaultRedactionRules="defaultRedactionRules"
      :statuses="statuses"
      :priorities="priorities"
      :webhookUrl="webhookUrl"
      :directionAmbiguous="directionAmbiguous"
    >
      <template #footer>
        <div class="flex flex-wrap items-center gap-2">
          <Button type="submit" :isLoading="formLoading">
            {{ isNewForm ? t('globals.messages.create') : t('globals.messages.save') }}
          </Button>
          <Button
            v-if="provider === 'scion' && !isNewForm"
            type="button"
            variant="outline"
            class="gap-1.5 px-3"
            @click="openHistory"
          >
            <History class="size-4" aria-hidden="true" />
            {{ t('admin.integrations.history.button') }}
          </Button>
        </div>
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
import { History } from 'lucide-vue-next'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import api from '@/api'
import IntegrationForm from '@/features/admin/integrations/IntegrationForm.vue'
import WebhookSetupDialog from '@/views/admin/integrations/WebhookSetupDialog.vue'
import {
  DEFAULT_DIGEST,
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
const defaultRedactionRules = ref([])
const statuses = ref([])
const priorities = ref([])
const directionAmbiguous = ref(false)
const showWebhookDialog = ref(false)
const createdIntegrationId = ref(0)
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
  sync_direction: provider.value === 'github' ? 'inbound' : 'outbound',
  mail_customer: true,
  reply_mode: 'immediate',
  digest: { ...DEFAULT_DIGEST, flush_labels: [] },
  close_on_close: false,
  closed_status: 'Closed',
  sla_warn_before: '30m',
  sla_warn_mode: 'fixed',
  redaction_enabled: true,
  redaction_mode: 'terms',
  redaction_rules: null,
  redaction_terms: [],
  redaction_prompt: '',
  ai_redaction_provider_id: 0,
  api_token: '',
  webhook_secret: '',
  base_url: '',
  projects: [],
  labels: [],
  inbound_labels: [],
  opened_status: '',
  status_map: [],
  trigger_tag: '',
  trigger: { tags: [], statuses: [], priorities: [] },
  outbound_rules: [],
  outbound_project: '',
  outbound_repository: '',
  repositories: [],
  tls_insecure: false,
  ca_cert: '',
  baseline_on_first_run: true,
  sync_comments: true,
  sync_replies: false,
  tags: provider.value === 'github' ? ['GitHub'] : provider.value === 'scion' ? ['Scion'] : []
}

const form = useForm({
  validationSchema: computed(() =>
    toTypedSchema(
      createFormSchema(t, {
        provider: provider.value,
        isNew: isNewForm.value,
        statuses: statuses.value
      })
    )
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
      createdIntegrationId.value = created.id
      createdWebhookUrl.value = created.webhook_url
      createdWebhookSecret.value = created.webhook_secret
      showWebhookDialog.value = true
    }
    // The saved instance now runs a single direction, so the ambiguous
    // direction hint no longer applies.
    directionAmbiguous.value = false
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

const openHistory = () => {
  router.push({ name: 'scion-integration-history', params: { id: props.id } })
}

const finishCreate = () => {
  showWebhookDialog.value = false
  if (provider.value === 'scion' && createdIntegrationId.value) {
    // Scion generates the signing secret itself, so the admin creates the
    // subscription first and pastes that secret on the edit page, which shows
    // both the webhook URL and the secret field.
    router.push({ name: 'edit-scion-integration', params: { id: createdIntegrationId.value } })
    return
  }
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

  try {
    const resp = await api.getStatuses()
    statuses.value = resp.data.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }

  try {
    const resp = await api.getPriorities()
    priorities.value = resp.data.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }

  try {
    const resp = await api.getDefaultRedactionRules()
    defaultRedactionRules.value = resp.data.data || []
    if (!props.id) {
      form.setFieldValue('redaction_rules', defaultRedactionRules.value.map((rule) => ({ ...rule })))
    }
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
    directionAmbiguous.value = Boolean(integration.direction_ambiguous)
    form.setValues(
      {
        ...integration,
        reply_mode: integration.reply_mode || 'immediate',
        digest: {
          ...DEFAULT_DIGEST,
          ...(integration.digest || {}),
          flush_on_reopen:
            integration.digest?.flush_on_reopen ??
            integration.digest?.flush_on_state_change ??
            false,
          flush_labels: [...(integration.digest?.flush_labels || [])]
        },
        api_token: '',
        outbound_rules: integration.outbound_rules.map((rule) => ({
          ...rule,
          sla_warn_before: rule.sla_warn_before || integration.sla_warn_before || '30m'
        })),
        // The API reports "off" for a disabled instance; the mode only runs
        // while redaction is enabled.
        redaction_mode: integration.redaction_mode === 'off' ? 'terms' : integration.redaction_mode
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
