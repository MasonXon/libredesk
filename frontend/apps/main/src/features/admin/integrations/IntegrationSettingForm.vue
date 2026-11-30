<template>
  <form @submit="onSubmit" novalidate class="space-y-8 w-full">
    <Tabs v-model="activeTab" default-value="sync">
      <TabsList class="w-max justify-start">
        <TabsTrigger value="sync">{{ t('admin.integrations.sync') }}</TabsTrigger>
        <TabsTrigger value="gitlab">{{ t('admin.integrations.gitlab') }}</TabsTrigger>
        <TabsTrigger value="github">{{ t('admin.integrations.github') }}</TabsTrigger>
        <TabsTrigger value="redaction">{{ t('admin.integrations.redaction') }}</TabsTrigger>
        <TabsTrigger value="aiRedaction">{{ t('admin.integrations.aiRedaction') }}</TabsTrigger>
      </TabsList>

      <TabsContent value="sync" forceMount>
        <FormGrid>
          <FormField v-slot="{ field }" name="sync_interval">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.syncInterval') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="60s" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.syncInterval.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="inbox_id">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.inboxId') }}</FormLabel>
              <FormControl>
                <Input type="number" min="0" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.inboxId.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="sla_warn_before">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.slaWarnBefore') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="30m" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.slaWarnBefore.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="mail_customer">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.mailCustomer')"
                :description="t('admin.integrations.mailCustomer.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="close_on_close">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.closeOnClose')"
                :description="t('admin.integrations.closeOnClose.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="closed_status">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.closedStatus') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="Closed" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.closedStatus.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </TabsContent>

      <TabsContent value="gitlab" forceMount>
        <FormGrid>
          <FormField v-slot="{ componentField, handleChange }" name="gitlab_enabled">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.gitlab.enabled')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="gitlab_base_url">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.gitlab.baseURL') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="https://gitlab.example.com" v-bind="field" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="gitlab_token">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.gitlab.token') }}</FormLabel>
              <FormControl>
                <Input type="password" autocomplete="new-password" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.token.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="gitlab_project">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.gitlab.project') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="group/project" v-bind="field" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="gitlab_trigger_tag">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.gitlab.triggerTag') }}</FormLabel>
              <FormControl>
                <Input type="text" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.gitlab.triggerTag.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="gitlab_webhook_secret">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.gitlab.webhookSecret') }}</FormLabel>
              <FormControl>
                <Input type="password" autocomplete="new-password" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.gitlab.webhookSecret.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="gitlab_labels">
            <FormItem>
              <FormLabel>{{ t('globals.terms.label', 2) }}</FormLabel>
              <FormControl>
                <TagsInput
                  :modelValue="componentField.modelValue || []"
                  @update:modelValue="handleChange"
                >
                  <TagsInputItem
                    v-for="item in componentField.modelValue || []"
                    :key="item"
                    :value="item"
                  >
                    <TagsInputItemText />
                    <TagsInputItemDelete />
                  </TagsInputItem>
                  <TagsInputInput placeholder="support" />
                </TagsInput>
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.gitlab.labels.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </TabsContent>

      <TabsContent value="github" forceMount>
        <FormGrid>
          <FormField v-slot="{ componentField, handleChange }" name="github_enabled">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.github.enabled')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="github_token">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.github.token') }}</FormLabel>
              <FormControl>
                <Input type="password" autocomplete="new-password" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.token.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="github_repositories">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.github.repositories') }}</FormLabel>
              <FormControl>
                <TagsInput
                  :modelValue="componentField.modelValue || []"
                  @update:modelValue="handleChange"
                >
                  <TagsInputItem
                    v-for="item in componentField.modelValue || []"
                    :key="item"
                    :value="item"
                  >
                    <TagsInputItemText />
                    <TagsInputItemDelete />
                  </TagsInputItem>
                  <TagsInputInput placeholder="owner/repo" />
                </TagsInput>
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.github.repositories.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="github_tls_insecure">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.github.tlsInsecure')"
                :description="t('admin.integrations.github.tlsInsecure.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="github_ca_cert">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.github.caCert') }}</FormLabel>
              <FormControl>
                <Textarea rows="4" class="font-mono text-xs" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.github.caCert.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="github_baseline_on_first_run">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.github.baselineOnFirstRun')"
                :description="t('admin.integrations.github.baselineOnFirstRun.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="github_sync_comments">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.github.syncComments')"
                :description="t('admin.integrations.github.syncComments.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="github_webhook_secret">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.github.webhookSecret') }}</FormLabel>
              <FormControl>
                <Input type="password" autocomplete="new-password" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.github.webhookSecret.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="github_tags">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.github.tags') }}</FormLabel>
              <FormControl>
                <TagsInput
                  :modelValue="componentField.modelValue || []"
                  @update:modelValue="handleChange"
                >
                  <TagsInputItem
                    v-for="item in componentField.modelValue || []"
                    :key="item"
                    :value="item"
                  >
                    <TagsInputItemText />
                    <TagsInputItemDelete />
                  </TagsInputItem>
                  <TagsInputInput placeholder="GitHub" />
                </TagsInput>
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.github.tags.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </TabsContent>

      <TabsContent value="redaction" forceMount>
        <FormGrid>
          <FormField v-slot="{ componentField, handleChange }" name="redaction_enabled">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.redaction.enabled')"
                :description="t('admin.integrations.redaction.enabled.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ componentField, handleChange }" name="redaction_terms">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.redaction.terms') }}</FormLabel>
              <FormControl>
                <TagsInput
                  :modelValue="componentField.modelValue || []"
                  @update:modelValue="handleChange"
                >
                  <TagsInputItem
                    v-for="item in componentField.modelValue || []"
                    :key="item"
                    :value="item"
                  >
                    <TagsInputItemText />
                    <TagsInputItemDelete />
                  </TagsInputItem>
                  <TagsInputInput
                    :placeholder="t('admin.integrations.redaction.terms.placeholder')"
                  />
                </TagsInput>
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.redaction.terms.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </TabsContent>

      <TabsContent value="aiRedaction" forceMount>
        <FormGrid>
          <FormField v-slot="{ componentField, handleChange }" name="ai_redaction_enabled">
            <FormItem>
              <SwitchField
                :title="t('admin.integrations.aiRedaction.enabled')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="ai_redaction_url">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.aiRedaction.url') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="https://redact.example.com" v-bind="field" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="ai_redaction_key">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.aiRedaction.key') }}</FormLabel>
              <FormControl>
                <Input type="password" autocomplete="new-password" v-bind="field" />
              </FormControl>
              <FormDescription>
                {{ t('admin.integrations.token.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <FormField v-slot="{ field }" name="ai_redaction_model">
            <FormItem>
              <FormLabel>{{ t('admin.integrations.aiRedaction.model') }}</FormLabel>
              <FormControl>
                <Input type="text" v-bind="field" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </TabsContent>
    </Tabs>

    <div class="flex border-t border-border pt-4">
      <Button type="submit" :isLoading="formLoading">{{ submitLabel }}</Button>
    </div>
  </form>
</template>

<script setup>
import { watch, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { createFormSchema } from './formSchema.js'
import FormGrid from '@shared-ui/components/FormGrid.vue'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import { Button } from '@shared-ui/components/ui/button/index.js'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage
} from '@shared-ui/components/ui/form/index.js'
import {
  TagsInput,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText
} from '@shared-ui/components/ui/tags-input/index.js'
import { Input } from '@shared-ui/components/ui/input/index.js'
import { Textarea } from '@shared-ui/components/ui/textarea/index.js'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@shared-ui/components/ui/tabs'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const { t } = useI18n()
const emitter = useEmitter()
const formLoading = ref(false)
const activeTab = ref('sync')
const props = defineProps({
  initialValues: {
    type: Object,
    required: false
  },
  submitForm: {
    type: Function,
    required: true
  },
  submitLabel: {
    type: String,
    required: false,
    default: ''
  }
})

const submitLabel = props.submitLabel || t('globals.messages.save')
const form = useForm({
  validationSchema: toTypedSchema(createFormSchema(t))
})

const FIELDS_BY_TAB = {
  sync: [
    'sync_interval',
    'inbox_id',
    'sla_warn_before',
    'mail_customer',
    'close_on_close',
    'closed_status'
  ],
  gitlab: [
    'gitlab_enabled',
    'gitlab_base_url',
    'gitlab_token',
    'gitlab_project',
    'gitlab_labels',
    'gitlab_trigger_tag',
    'gitlab_webhook_secret'
  ],
  github: [
    'github_enabled',
    'github_token',
    'github_repositories',
    'github_tls_insecure',
    'github_ca_cert',
    'github_baseline_on_first_run',
    'github_sync_comments',
    'github_tags',
    'github_webhook_secret'
  ],
  redaction: ['redaction_enabled', 'redaction_terms'],
  aiRedaction: [
    'ai_redaction_enabled',
    'ai_redaction_url',
    'ai_redaction_key',
    'ai_redaction_model'
  ]
}

const TAB_BY_FIELD = Object.fromEntries(
  Object.entries(FIELDS_BY_TAB).flatMap(([tab, fields]) => fields.map((field) => [field, tab]))
)

const onSubmit = form.handleSubmit(
  async (values) => {
    try {
      formLoading.value = true
      await props.submitForm(values)
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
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
  },
  ({ errors }) => {
    activeTab.value = TAB_BY_FIELD[Object.keys(errors)[0]] ?? activeTab.value
  }
)

// Watch for changes in initialValues and update the form.
watch(
  () => props.initialValues,
  (newValues) => {
    if (Object.keys(newValues).length === 0) {
      return
    }
    form.setValues(newValues, false)
  },
  { deep: true }
)
</script>
