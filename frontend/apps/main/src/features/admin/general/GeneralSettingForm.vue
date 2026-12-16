<template>
  <form @submit="onSubmit" novalidate class="settings-form w-full">
    <fieldset class="settings-card min-w-0">
      <legend class="sr-only">{{ t('globals.terms.workspace') }}</legend>
      <h2>{{ t('globals.terms.workspace') }}</h2>
      <p>{{ t('admin.general.help') }}</p>
      <FormGrid class="workspace-grid">
        <FormField v-slot="{ field }" name="site_name">
          <FormItem>
            <FormLabel>{{ t('admin.general.siteName') }}</FormLabel>
            <FormControl>
              <Input type="text" v-bind="field" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ field }" name="root_url">
          <FormItem>
            <FormLabel>
              {{ t('globals.terms.rootURL') }}
            </FormLabel>
            <FormControl>
              <Input type="text" v-bind="field" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField }" name="lang">
          <FormItem>
            <FormLabel>{{ t('globals.terms.language') }}</FormLabel>
            <FormControl>
              <Select v-bind="componentField" :modelValue="componentField.modelValue">
                <SelectTrigger>
                  <SelectValue :placeholder="t('admin.general.language.placeholder')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem
                      v-for="lang in availableLanguages"
                      :key="lang.code"
                      :value="lang.code"
                    >
                      {{ lang.name }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ value, handleChange, handleBlur, meta }" name="timezone">
          <FormItem>
            <FormLabel>
              {{ t('globals.terms.timezone') }}
            </FormLabel>
            <FormControl>
              <ComboBox
                :model-value="value"
                :items="timeZoneOptions"
                virtual
                :default-label="value"
                :placeholder="t('admin.general.timezone.placeholder')"
                @update:model-value="(v) => handleChange(v, meta.validated)"
                @blur="handleBlur"
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="business_hours_id">
          <FormItem>
            <FormLabel>
              {{ t('globals.terms.businessHour', 2) }}
            </FormLabel>
            <FormControl>
              <Select v-bind="componentField">
                <SelectTrigger>
                  <SelectValue :placeholder="t('admin.general.businessHours.placeholder')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem v-for="bh in businessHours" :key="bh.id" :value="bh.id">
                      {{ bh.name }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
      <FormGrid class="workspace-grid mt-0">
        <FormField v-slot="{ componentField, handleChange }" name="show_conversation_subject">
          <FormItem>
            <SwitchField
              :title="t('admin.general.showConversationSubject')"
              :description="t('admin.general.showConversationSubject.description')"
              :checked="componentField.modelValue"
              @update:checked="handleChange"
            />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField, handleChange }" name="block_assign_away_reassigning">
          <FormItem>
            <SwitchField
              :title="t('admin.general.blockAssignAwayReassigning')"
              :description="t('admin.general.blockAssignAwayReassigning.description')"
              :checked="componentField.modelValue"
              @update:checked="handleChange"
            />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField, handleChange }" name="check_updates">
          <FormItem>
            <SwitchField
              :title="t('admin.general.checkUpdates')"
              :description="t('admin.general.checkUpdates.description')"
              :checked="componentField.modelValue"
              @update:checked="handleChange"
            />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField, handleChange }" name="force_2fa_admins">
          <FormItem>
            <SwitchField
              :title="t('admin.general.force2FAAdmins')"
              :description="t('admin.general.force2FAAdmins.description')"
              :checked="componentField.modelValue"
              @update:checked="handleChange"
            />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField, handleChange }" name="force_2fa_agents">
          <FormItem>
            <SwitchField
              :title="t('admin.general.force2FAAgents')"
              :description="t('admin.general.force2FAAgents.description')"
              :checked="componentField.modelValue"
              @update:checked="handleChange"
            />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField, handleChange }" name="force_2fa_all">
          <FormItem>
            <SwitchField
              :title="t('admin.general.force2FAAll')"
              :description="t('admin.general.force2FAAll.description')"
              :checked="componentField.modelValue"
              @update:checked="handleChange"
            />
          </FormItem>
        </FormField>
        <FormField v-slot="{ componentField }" name="force_2fa_grace_hours">
          <FormItem>
            <FormLabel>{{ t('admin.general.force2FAGraceHours') }}</FormLabel>
            <FormControl>
              <Input type="number" min="0" max="720" v-bind="componentField" />
            </FormControl>
            <FormDescription>
              {{ t('admin.general.force2FAGraceHours.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
    </fieldset>
    <fieldset class="settings-card min-w-0">
      <legend class="sr-only">{{ t('globals.terms.branding') }}</legend>
      <h2>{{ t('globals.terms.branding') }}</h2>
      <FormGrid>
        <FormField v-slot="{ field }" name="logo_url" :value="props.initialValues.logo_url">
          <FormItem>
            <FormLabel>{{ t('globals.terms.logoUrl') }}</FormLabel>
            <FormControl>
              <Input type="text" v-bind="field" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
        <FormField v-slot="{ field }" name="favicon_url" :value="props.initialValues.favicon_url">
          <FormItem>
            <FormLabel>{{ t('admin.general.faviconURL') }}</FormLabel>
            <FormControl>
              <Input type="text" v-bind="field" />
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
        <FormField v-slot="{ field }" name="brand_name">
          <FormItem>
            <FormLabel>{{ t('globals.terms.brandName') }}</FormLabel>
            <FormControl>
              <Input type="text" v-bind="field" :placeholder="props.initialValues?.site_name" />
            </FormControl>
            <FormDescription>
              {{ t('admin.general.brandName.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
      <FormGrid class="mt-0">
        <FormField v-slot="{ field }" name="email_footer">
          <FormItem>
            <FormLabel>{{ t('admin.general.emailFooter') }}</FormLabel>
            <FormControl>
              <Textarea rows="4" v-bind="field" class="font-mono text-xs" />
            </FormControl>
            <FormDescription>
              {{ t('admin.general.emailFooter.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
    </fieldset>
    <fieldset class="settings-card min-w-0">
      <legend class="sr-only">{{ t('admin.general.loginFooter') }}</legend>
      <h2>{{ t('admin.general.loginFooter') }}</h2>
      <p>{{ t('admin.general.loginFooter.description') }}</p>
      <FormGrid class="mt-0">
        <FormField v-slot="{ field }" name="login_footer">
          <FormItem>
            <FormControl>
              <Textarea rows="4" v-bind="field" class="font-mono text-xs" />
            </FormControl>
            <FormDescription>
              {{ t('admin.general.loginFooter.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
    </fieldset>
    <fieldset class="settings-card min-w-0">
      <legend class="sr-only">{{ t('globals.terms.file', 2) }}</legend>
      <h2>{{ t('globals.terms.file', 2) }}</h2>
      <FormGrid>
        <FormField
          v-slot="{ field }"
          name="max_file_upload_size"
          :value="props.initialValues.max_file_upload_size"
        >
          <FormItem>
            <FormLabel>
              {{ t('admin.general.maxAllowedFileUploadSize') }}
            </FormLabel>
            <FormControl>
              <Input type="number" placeholder="10" v-bind="field" />
            </FormControl>
            <FormDescription>
              {{ t('admin.general.maxAllowedFileUploadSize.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
        <FormField name="allowed_file_upload_extensions" v-slot="{ componentField, handleChange }">
          <FormItem>
            <FormLabel>
              {{ t('admin.general.allowedFileUploadExtensions') }}
            </FormLabel>
            <FormControl>
              <TagsInput :modelValue="componentField.modelValue" @update:modelValue="handleChange">
                <TagsInputItem v-for="item in componentField.modelValue" :key="item" :value="item">
                  <TagsInputItemText />
                  <TagsInputItemDelete />
                </TagsInputItem>
                <TagsInputInput placeholder="jpg" />
              </TagsInput>
            </FormControl>
            <FormDescription>
              {{ t('admin.general.allowedFileUploadExtensions.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>
    </fieldset>
    <div class="settings-actions">
      <Button type="button" variant="outline" :disabled="formLoading" @click="resetForm">
        {{ t('globals.messages.cancel') }}
      </Button>
      <Button type="submit" :isLoading="formLoading">{{ submitLabel }}</Button>
    </div>
  </form>
</template>

<script setup>
import FormGrid from '@shared-ui/components/FormGrid.vue'
import { watch, ref, onMounted } from 'vue'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { createFormSchema } from './formSchema.js'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
  FormDescription
} from '@shared-ui/components/ui/form/index.js'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select/index.js'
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
import { timeZoneOptions } from '@main/constants/timezones.js'
import ComboBox from '@shared-ui/components/ui/combobox/ComboBox.vue'
import { useI18n } from 'vue-i18n'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import api from '@main/api/index.js'

const emitter = useEmitter()
const { t } = useI18n()
const businessHours = ref({})
const formLoading = ref(false)
const props = defineProps({
  initialValues: {
    type: Object,
    required: false
  },
  availableLanguages: {
    type: Array,
    default: () => []
  },
  submitForm: {
    type: Function,
    required: true
  },
  submitLabel: {
    type: String,
    required: false,
    default: ''
  },
  isLoading: {
    type: Boolean,
    default: false
  }
})

const submitLabel = props.submitLabel || t('globals.messages.save')
const form = useForm({
  validationSchema: toTypedSchema(createFormSchema(t))
})

onMounted(() => {
  fetchBusinessHours()
})

const fetchBusinessHours = async () => {
  try {
    const response = await api.getAllBusinessHours()
    // Convert business hours id to string
    response.data.data.forEach((bh) => {
      bh.id = bh.id.toString()
    })
    businessHours.value = response.data.data
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
}

const resetForm = () => {
  if (Object.keys(props.initialValues).length) {
    form.resetForm({ values: { ...props.initialValues } })
  } else {
    form.resetForm()
  }
}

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
    // Convert business hours id to string
    if (newValues.business_hours_id)
      newValues.business_hours_id = newValues.business_hours_id.toString()
    form.setValues(newValues, false)
  },
  { deep: true }
)
</script>

<style scoped>
.settings-form {
  display: grid;
  align-content: start;
  gap: 12px;
}

.settings-card {
  border: 1px solid hsl(var(--border));
  border-radius: 0.75rem;
  background: hsl(var(--card));
  padding: 16px;
  container-type: inline-size;
}

.settings-card h2 {
  margin: 0 0 6px;
  font-size: 17px;
  font-weight: 600;
  line-height: 1.35;
}

.settings-card > p {
  margin: 0 0 18px;
  color: hsl(var(--muted-foreground));
  font-size: 13px;
}

.settings-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.workspace-grid.form-grid {
  grid-template-columns: minmax(0, 1fr);
}

@container (min-width: 32rem) {
  .workspace-grid.form-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
