<template>
  <form @submit.prevent="onSubmit" class="space-y-8">
    <div :class="FIELD_GRID_CLASS">
      <div v-for="field in nameFields" :key="field.name" :class="FIELD_COLUMN_CLASS">
        <FormField v-slot="{ componentField }" :name="field.name">
          <FormItem class="flex flex-col">
            <FormLabel class="flex items-center">{{ field.label }}</FormLabel>
            <FormControl><Input v-bind="componentField" type="text" /></FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
      </div>
    </div>

    <FormField v-slot="{ componentField }" name="avatar_url">
      <FormItem
        ><FormControl><Input v-bind="componentField" type="hidden" /></FormControl
      ></FormItem>
    </FormField>

    <div :class="FIELD_GRID_CLASS">
      <div :class="FIELD_COLUMN_CLASS">
        <FormField v-slot="{ componentField }" name="email">
          <FormItem class="flex flex-col">
            <FormLabel class="flex items-center">{{ t('globals.terms.email') }}</FormLabel>
            <FormControl><Input v-bind="componentField" type="email" /></FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
      </div>

      <div :class="FIELD_COLUMN_CLASS">
        <PhoneNumberInput />
      </div>
    </div>

    <FormField v-if="showPassword" v-slot="{ field }" name="new_password">
      <FormItem class="max-w-xl">
        <FormLabel>{{ t('globals.terms.setPassword') }}</FormLabel>
        <FormControl>
          <Input type="password" v-bind="field" />
        </FormControl>
        <FormMessage />
      </FormItem>
    </FormField>

    <div :class="FIELD_GRID_CLASS">
      <div :class="FIELD_COLUMN_CLASS">
        <FormField v-slot="{ componentField }" name="company">
          <FormItem class="flex flex-col">
            <FormLabel class="flex items-center">{{ t('globals.terms.company') }}</FormLabel>
            <FormControl><Input v-bind="componentField" type="text" /></FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
      </div>

      <div :class="FIELD_COLUMN_CLASS">
        <FormField v-slot="{ componentField }" name="country">
          <FormItem class="flex flex-col">
            <FormLabel class="flex items-center">{{ t('globals.terms.country') }}</FormLabel>
            <FormControl>
              <ComboBox
                v-bind="componentField"
                :items="countryOptions"
                :placeholder="t('globals.terms.select')"
                button-class="bg-transparent"
              >
                <template #item="{ item }">
                  <div class="flex items-center gap-2">
                    <span v-if="item.emoji">{{ item.emoji }}</span>
                    <span class="text-sm">{{ item.label }}</span>
                  </div>
                </template>

                <template #selected="{ selected }">
                  <div class="flex items-center gap-1">
                    <span v-if="selected" class="text-lg">{{ selected.emoji }}</span>
                    <span v-if="selected" class="text-sm">{{ selected.label }}</span>
                  </div>
                </template>
              </ComboBox>
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>
      </div>
    </div>

    <div
      v-if="userStore.can('contacts:write') && showActions"
      class="flex items-center justify-end gap-2 border-t border-border pt-4"
    >
      <Button v-if="onCancel" type="button" variant="outline" @click="onCancel">
        {{ t('globals.messages.cancel') }}
      </Button>
      <Button type="submit" :isLoading="formLoading" :disabled="formLoading">
        {{ submitLabel || t('contact.updateContact') }}
      </Button>
    </div>
  </form>
</template>

<script setup>
import { computed } from 'vue'

const FIELD_COLUMN_CLASS = 'min-w-0'
const FIELD_GRID_CLASS = 'grid gap-6 sm:grid-cols-2'

import {
  FormField,
  FormItem,
  FormLabel,
  FormControl,
  FormMessage
} from '@shared-ui/components/ui/form'
import { Input } from '@shared-ui/components/ui/input'
import { Button } from '@shared-ui/components/ui/button'
import ComboBox from '@shared-ui/components/ui/combobox/ComboBox.vue'
import PhoneNumberInput from '@shared-ui/components/PhoneNumberInput.vue'
import { countryOptions } from '@shared-ui/constants/countries.js'
import { useI18n } from 'vue-i18n'
import { useUserStore } from '@main/stores/user'

const props = defineProps({
  formLoading: { type: Boolean, default: false },
  onSubmit: { type: Function, required: true },
  submitLabel: { type: String, default: '' },
  onCancel: { type: Function, default: null },
  showActions: { type: Boolean, default: true },
  showPassword: { type: Boolean, default: false }
})

defineExpose({ submit: () => props.onSubmit() })

const { t, locale } = useI18n()
const userStore = useUserStore()

// Chinese forms put the surname first; the field values keep their API meaning.
const nameFields = computed(() => {
  const fields = [
    { name: 'first_name', label: t('globals.terms.firstName') },
    { name: 'last_name', label: t('globals.terms.lastName') }
  ]
  return String(locale.value).startsWith('zh') ? fields.reverse() : fields
})
</script>
