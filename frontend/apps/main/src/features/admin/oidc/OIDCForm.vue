<template>
  <form @submit="onSubmit" class="space-y-6">
    <FormField name="enabled" v-slot="{ value, handleChange }" v-if="!isNewForm">
      <FormItem>
        <FormControl>
          <div class="flex items-center space-x-2">
            <Checkbox
              :aria-label="$t('globals.terms.enabled')"
              :checked="value"
              @update:checked="handleChange"
            />
            <Label>{{ $t('globals.terms.enabled') }}</Label>
          </div>
        </FormControl>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField name="enabled_for_portal" v-slot="{ value, handleChange }">
      <FormItem>
        <FormControl>
          <div class="flex items-center space-x-2">
            <Checkbox id="enabled-for-portal" :checked="value" @update:checked="handleChange" />
            <Label for="enabled-for-portal">{{ $t('admin.sso.enabledForPortal') }}</Label>
          </div>
        </FormControl>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormGrid>
      <FormField v-slot="{ componentField }" name="provider">
        <FormItem>
          <FormLabel>{{ $t('globals.terms.provider') }}</FormLabel>
          <FormControl>
            <Select v-bind="componentField">
              <SelectTrigger>
                <SelectValue :placeholder="t('placeholders.selectProvider')" />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="Google"> Google </SelectItem>
                  <SelectItem value="Microsoft"> Microsoft </SelectItem>
                  <SelectItem value="Custom"> Custom </SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField }" name="name">
        <FormItem>
          <FormLabel>{{ $t('globals.terms.name') }}</FormLabel>
          <FormControl>
            <Input type="text" placeholder="Google" v-bind="componentField" />
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>
    </FormGrid>
    <FormGrid>
      <FormField v-slot="{ componentField }" name="provider_url">
        <FormItem>
          <FormLabel>{{ $t('globals.terms.providerURL') }}</FormLabel>
          <FormControl>
            <Input type="text" placeholder="https://accounts.google.com" v-bind="componentField" />
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField }" name="logo_url">
        <FormItem>
          <FormLabel>{{ $t('globals.terms.logoUrl') }}</FormLabel>
          <FormControl>
            <Input type="text" placeholder="https://example.com/logo.svg" v-bind="componentField" />
          </FormControl>
          <FormDescription>{{ $t('admin.sso.logoURLDescription') }}</FormDescription>
          <FormMessage />
        </FormItem>
      </FormField>
    </FormGrid>
    <FormGrid>
      <FormField v-slot="{ componentField }" name="client_id">
        <FormItem>
          <FormLabel>{{ $t('globals.terms.clientID') }}</FormLabel>
          <FormControl>
            <Input type="text" placeholder="" v-bind="componentField" />
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField }" name="client_secret">
        <FormItem>
          <FormLabel>{{ $t('globals.terms.clientSecret') }}</FormLabel>
          <FormControl>
            <Input type="password" placeholder="" v-bind="componentField" />
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>
    </FormGrid>
    <FormField v-slot="{ componentField }" name="redirect_uri" v-if="!isNewForm">
      <FormItem>
        <FormLabel>{{ $t('globals.terms.callbackURL') }}</FormLabel>
        <div class="flex items-center gap-2">
          <FormControl>
            <Input
              type="text"
              v-bind="componentField"
              readonly
              class="bg-muted text-muted-foreground cursor-default font-mono text-xs focus-visible:border-border-strong focus-visible:ring-0"
            />
          </FormControl>
          <CopyButton
            :text="componentField.modelValue || ''"
            :aria-label="$t('globals.terms.copy')"
          />
        </div>
        <FormDescription>{{ $t('admin.sso.setThisUrlForCallback') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField name="verify_email" v-slot="{ value, handleChange }">
      <FormItem>
        <FormControl>
          <div class="flex items-center space-x-2">
            <Checkbox id="verify-email" :checked="value" @update:checked="handleChange" />
            <Label for="verify-email">{{ $t('globals.messages.requireVerifiedEmail') }}</Label>
          </div>
        </FormControl>
        <FormDescription>{{ $t('admin.sso.verifyEmailDescription') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField name="require_approval" v-slot="{ value, handleChange }">
      <FormItem>
        <FormControl>
          <div class="flex items-center space-x-2">
            <Checkbox id="require-approval" :checked="value" @update:checked="handleChange" />
            <Label for="require-approval">{{ $t('admin.sso.requireApproval') }}</Label>
          </div>
        </FormControl>
        <FormDescription>{{ $t('admin.sso.requireApprovalDescription') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <Button type="submit" :isLoading="isLoading"> {{ submitLabel }} </Button>
  </form>
</template>

<script setup>
import FormGrid from '@shared-ui/components/FormGrid.vue'
import { watch, computed } from 'vue'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { createFormSchema } from './formSchema.js'
import { Checkbox } from '@shared-ui/components/ui/checkbox/index.js'
import { Label } from '@shared-ui/components/ui/label/index.js'
import { useI18n } from 'vue-i18n'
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
import { Input } from '@shared-ui/components/ui/input/index.js'
import CopyButton from '@/components/button/CopyButton.vue'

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
    default: () => ''
  },
  isNewForm: {
    type: Boolean
  },
  isLoading: {
    type: Boolean,
    required: false
  }
})
const { t } = useI18n()

const submitLabel = computed(() => {
  return (
    props.submitLabel ||
    (props.isNewForm ? t('globals.messages.create') : t('globals.messages.save'))
  )
})

const form = useForm({
  validationSchema: toTypedSchema(createFormSchema(t))
})

const onSubmit = form.handleSubmit((values) => {
  props.submitForm(values)
})

watch(
  () => props.initialValues,
  (newValues) => {
    // Built-in provider logos are a fallback, not a saved choice: keep the
    // field empty so the provider default stays in effect until a custom URL
    // is set.
    const logoURL = newValues?.logo_url || ''
    form.setValues(
      {
        ...newValues,
        logo_url: logoURL.startsWith('/images/') ? '' : logoURL,
        verify_email: newValues?.verify_email ?? true,
        require_approval: newValues?.require_approval ?? false
      },
      false
    )
  },
  { deep: true, immediate: true }
)
</script>
