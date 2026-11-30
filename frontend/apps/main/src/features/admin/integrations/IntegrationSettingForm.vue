<template>
  <form @submit="onSubmit" novalidate class="space-y-8 w-full">
    <fieldset class="min-w-0">
      <legend :class="SECTION_HEADING_CLASS">{{ t('admin.integrations.sync') }}</legend>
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
    </fieldset>

    <fieldset class="min-w-0">
      <legend :class="SECTION_HEADING_CLASS">{{ t('admin.integrations.gitlab') }}</legend>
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
                <TagsInputItem v-for="item in componentField.modelValue || []" :key="item" :value="item">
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
    </fieldset>

    <fieldset class="min-w-0">
      <legend :class="SECTION_HEADING_CLASS">{{ t('admin.integrations.github') }}</legend>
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
                <TagsInputItem v-for="item in componentField.modelValue || []" :key="item" :value="item">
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
                <TagsInputItem v-for="item in componentField.modelValue || []" :key="item" :value="item">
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
    </fieldset>

    <fieldset class="min-w-0">
      <legend :class="SECTION_HEADING_CLASS">{{ t('admin.integrations.redaction') }}</legend>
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
                <TagsInputItem v-for="item in componentField.modelValue || []" :key="item" :value="item">
                  <TagsInputItemText />
                  <TagsInputItemDelete />
                </TagsInputItem>
                <TagsInputInput :placeholder="t('admin.integrations.redaction.terms.placeholder')" />
              </TagsInput>
            </FormControl>
            <FormDescription>
              {{ t('admin.integrations.redaction.terms.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
    </fieldset>

    <fieldset class="min-w-0">
      <legend :class="SECTION_HEADING_CLASS">{{ t('admin.integrations.aiRedaction') }}</legend>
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
    </fieldset>

    <div class="flex border-t border-border pt-4">
      <Button type="submit" :isLoading="formLoading">{{ submitLabel }}</Button>
    </div>
  </form>
</template>

<script setup>
const SECTION_HEADING_CLASS = 'mb-4 ui-heading'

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
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const { t } = useI18n()
const emitter = useEmitter()
const formLoading = ref(false)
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

const onSubmit = form.handleSubmit(async (values) => {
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
})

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
