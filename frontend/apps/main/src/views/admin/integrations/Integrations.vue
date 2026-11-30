<template>
  <AdminSplitLayout>
    <template #content>
      <LoadingOverlay :loading="isLoading">
        <IntegrationSettingForm :submitForm="submitForm" :initial-values="initialValues" />
      </LoadingOverlay>
    </template>
    <template #help>
      <p>{{ $t('admin.integrations.help') }}</p>
    </template>
  </AdminSplitLayout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import LoadingOverlay from '@/components/layout/LoadingOverlay.vue'
import IntegrationSettingForm from '@/features/admin/integrations/IntegrationSettingForm.vue'
import AdminSplitLayout from '@/layouts/admin/AdminSplitLayout.vue'
import { useAppSettingsStore } from '@/stores/appSettings'
import api from '@/api'

// Form field name => settings key. Kept explicit because the keys contain dots
// that must not turn into nested form objects.
const FORM_KEYS = {
  sync_interval: 'integration.sync_interval',
  inbox_id: 'integration.inbox_id',
  mail_customer: 'integration.mail_customer',
  close_on_close: 'integration.close_on_close',
  closed_status: 'integration.closed_status',
  sla_warn_before: 'integration.sla_warn_before',
  gitlab_enabled: 'integration.gitlab.enabled',
  gitlab_base_url: 'integration.gitlab.base_url',
  gitlab_token: 'integration.gitlab.token',
  gitlab_project: 'integration.gitlab.project',
  gitlab_labels: 'integration.gitlab.labels',
  gitlab_trigger_tag: 'integration.gitlab.trigger_tag',
  gitlab_webhook_secret: 'integration.gitlab.webhook_secret',
  github_enabled: 'integration.github.enabled',
  github_token: 'integration.github.token',
  github_repositories: 'integration.github.repositories',
  github_tls_insecure: 'integration.github.tls_insecure',
  github_ca_cert: 'integration.github.ca_cert',
  github_baseline_on_first_run: 'integration.github.baseline_on_first_run',
  github_sync_comments: 'integration.github.sync_comments',
  github_tags: 'integration.github.tags',
  github_webhook_secret: 'integration.github.webhook_secret',
  redaction_enabled: 'integration.redaction.enabled',
  redaction_terms: 'integration.redaction.terms',
  ai_redaction_enabled: 'integration.ai_redaction.enabled',
  ai_redaction_url: 'integration.ai_redaction.url',
  ai_redaction_key: 'integration.ai_redaction.key',
  ai_redaction_model: 'integration.ai_redaction.model'
}

const initialValues = ref({})
const isLoading = ref(false)
const settingsStore = useAppSettingsStore()

onMounted(async () => {
  isLoading.value = true
  try {
    await settingsStore.fetchSettings('integrations')
    const data = settingsStore.settings
    initialValues.value = Object.fromEntries(
      Object.entries(FORM_KEYS).map(([field, key]) => [field, data[key]])
    )
  } finally {
    isLoading.value = false
  }
})

const submitForm = async (values) => {
  const payload = Object.fromEntries(
    Object.entries(FORM_KEYS).map(([field, key]) => [key, values[field] ?? null])
  )
  await api.updateSettings('integrations', payload)
  await settingsStore.fetchSettings('integrations')
}
</script>
