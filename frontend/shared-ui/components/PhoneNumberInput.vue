<template>
  <FormField v-slot="{ componentField, handleChange, meta }" :name="countryCodeName">
    <FormItem>
      <FormLabel class="flex items-center">
        {{ label || t('globals.terms.phoneNumber') }}
        <span v-if="required" class="text-destructive">*</span>
      </FormLabel>
      <div class="flex">
        <div class="shrink-0">
          <FormControl>
            <ComboBox
              v-bind="fieldBinding(componentField, handleChange, meta)"
              :items="allCountries"
              :placeholder="t('globals.terms.country')"
              button-class="h-[38px] w-auto min-w-[72px] justify-between gap-1 whitespace-nowrap rounded-r-none border-r-0 bg-surface-2 px-2"
            >
              <template #item="{ item }">
                <div class="flex items-center gap-2">
                  <span class="w-5 text-center">{{ item.emoji }}</span>
                  <span class="text-sm">{{ item.label }}</span>
                  <span class="ml-auto text-xs tabular-nums text-muted-foreground">
                    {{ item.calling_code }}
                  </span>
                </div>
              </template>

              <template #selected="{ selected }">
                <span class="flex items-center gap-1">
                  <span class="shrink-0 text-xs leading-none">{{ selected?.emoji || '🌐' }}</span>
                  <span class="shrink-0 text-xs tabular-nums">
                    {{ selected?.calling_code || '+86' }}
                  </span>
                </span>
              </template>
            </ComboBox>
          </FormControl>
        </div>

        <div class="min-w-0 flex-1">
          <FormField
            v-slot="{
              componentField: phoneField,
              handleChange: handlePhoneChange,
              meta: phoneMeta
            }"
            :name="phoneNumberName"
          >
            <FormItem>
              <FormControl>
                <Input
                  type="tel"
                  v-bind="fieldBinding(phoneField, handlePhoneChange, phoneMeta)"
                  :placeholder="placeholder || t('globals.terms.phoneNumber', 1)"
                  class="rounded-l-none"
                  inputmode="tel"
                />
              </FormControl>
              <FormMessage class="mt-1 text-sm" />
            </FormItem>
          </FormField>
        </div>
      </div>
      <FormMessage />
    </FormItem>
  </FormField>
</template>

<script setup>
import { FormField, FormItem, FormLabel, FormControl, FormMessage } from './ui/form'
import { Input } from './ui/input'
import ComboBox from './ui/combobox/ComboBox.vue'
import { countryCallingOptions as allCountries } from '@shared-ui/constants/countries.js'
import { useI18n } from 'vue-i18n'

const props = defineProps({
  countryCodeName: { type: String, default: 'phone_number_country_code' },
  phoneNumberName: { type: String, default: 'phone_number' },
  label: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  required: { type: Boolean, default: false },
  deferValidation: { type: Boolean, default: false }
})

const { t } = useI18n()

const fieldBinding = (componentField, handleChange, meta) => {
  if (!props.deferValidation) return componentField
  return {
    name: componentField.name,
    modelValue: componentField.modelValue,
    'onUpdate:modelValue': (value) => handleChange(value, meta.validated)
  }
}
</script>
