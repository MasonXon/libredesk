<template>
  <form @submit="onFormSubmit" novalidate class="settings-form w-full">
    <fieldset class="settings-card min-w-0">
      <legend class="sr-only">{{ t('admin.general.force2FA.title') }}</legend>
      <h2>{{ t('admin.general.force2FA.title') }}</h2>
      <p>{{ t('admin.general.force2FA.description') }}</p>

      <FormField v-slot="{ componentField, handleChange }" name="enabled">
        <FormItem>
          <SwitchField
            :title="t('admin.general.force2FA.enable')"
            :description="t('admin.general.force2FA.enable.description')"
            :checked="componentField.modelValue"
            @update:checked="handleChange"
          />
        </FormItem>
      </FormField>

      <div v-show="form.values.enabled" data-testid="force-2fa-scope-options" class="mt-4 grid gap-4">
        <FormField v-slot="{ componentField }" name="scope">
          <FormItem>
            <FormLabel>{{ t('admin.general.force2FA.scope') }}</FormLabel>
            <FormControl>
              <RadioGroup
                v-bind="componentField"
                :aria-label="t('admin.general.force2FA.scope')"
                class="grid gap-2"
              >
                <div
                  v-for="option in scopeOptions"
                  :key="option.value"
                  class="flex items-start gap-3 rounded-lg border border-border p-3"
                >
                  <RadioGroupItem
                    :id="`force-2fa-${option.value}`"
                    :value="option.value"
                    class="mt-0.5"
                  />
                  <div class="min-w-0">
                    <Label :for="`force-2fa-${option.value}`" class="text-[13px] font-semibold">
                      {{ t(option.label) }}
                    </Label>
                    <p class="mt-1 text-xs text-muted-foreground">
                      {{ t(option.description) }}
                    </p>
                  </div>
                </div>
              </RadioGroup>
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="grace_hours">
          <FormItem>
            <FormLabel>{{ t('admin.general.force2FAGraceHours') }}</FormLabel>
            <FormControl>
              <Input
                type="number"
                min="0"
                max="720"
                class="max-w-40"
                v-bind="componentField"
              />
            </FormControl>
            <FormDescription>
              {{ t('admin.general.force2FAGraceHours.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </div>
    </fieldset>

    <div v-if="!hideActions" class="settings-actions">
      <Button type="button" variant="outline" :disabled="formLoading" @click="resetForm">
        {{ t('globals.messages.cancel') }}
      </Button>
      <Button type="submit" :isLoading="formLoading">{{ t('globals.messages.save') }}</Button>
    </div>
  </form>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { useI18n } from 'vue-i18n'
import { Button } from '@shared-ui/components/ui/button/index.js'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage
} from '@shared-ui/components/ui/form/index.js'
import { Input } from '@shared-ui/components/ui/input/index.js'
import { Label } from '@shared-ui/components/ui/label/index.js'
import { RadioGroup, RadioGroupItem } from '@shared-ui/components/ui/radio-group/index.js'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import {
  createForce2FASchema,
  deriveForce2FAState,
  normalizeGraceHours
} from './force2fa.js'

const props = defineProps({
  initialValues: {
    type: Object,
    required: false,
    default: () => ({})
  },
  submitForm: {
    type: Function,
    required: true
  },
  hideActions: {
    type: Boolean,
    default: false
  },
  showToast: {
    type: Boolean,
    default: true
  }
})

const emit = defineEmits(['submit-request'])
const emitter = useEmitter()
const { t } = useI18n()
const formLoading = ref(false)
const scopeOptions = [
  {
    value: 'admins',
    label: 'admin.general.force2FA.scope.admins',
    description: 'admin.general.force2FA.scope.admins.description'
  },
  {
    value: 'agents',
    label: 'admin.general.force2FA.scope.agents',
    description: 'admin.general.force2FA.scope.agents.description'
  },
  {
    value: 'all',
    label: 'admin.general.force2FA.scope.all',
    description: 'admin.general.force2FA.scope.all.description'
  }
]

const form = useForm({
  validationSchema: toTypedSchema(createForce2FASchema(t)),
  initialValues: deriveForce2FAState(props.initialValues)
})

const resetForm = () => {
  form.resetForm({ values: deriveForce2FAState(props.initialValues) })
}

const onSubmit = form.handleSubmit(async (values) => {
  const normalizedValues = {
    ...values,
    grace_hours: normalizeGraceHours(
      values.grace_hours,
      deriveForce2FAState(props.initialValues).grace_hours
    )
  }

  try {
    formLoading.value = true
    await props.submitForm(normalizedValues)
    form.resetForm({ values: normalizedValues }, { force: true })
    if (props.showToast) {
      emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
        description: t('globals.messages.savedSuccessfully')
      })
    }
    return true
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
    return false
  } finally {
    formLoading.value = false
  }
})

const onFormSubmit = (event) => {
  if (!props.hideActions) {
    onSubmit(event)
    return
  }
  event.preventDefault()
  emit('submit-request')
}

const validate = () => form.validate()
defineExpose({ submit: onSubmit, reset: resetForm, validate })

watch(
  () => props.initialValues,
  (values) => {
    if (!values || Object.keys(values).length === 0) return
    if (form.meta.value.dirty) return
    form.resetForm({ values: deriveForce2FAState(values) }, { force: true })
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
</style>
