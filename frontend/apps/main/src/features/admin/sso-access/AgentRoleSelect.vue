<template>
  <Select :model-value="selectedValue" @update:model-value="onValueChange">
    <SelectTrigger :id="id" :aria-label="ariaLabel">
      <SelectValue :placeholder="$t('ssoAccess.defaultAgentRole')" />
    </SelectTrigger>
    <SelectContent>
      <SelectGroup>
        <SelectItem value="default">{{ $t('ssoAccess.defaultAgentRole') }}</SelectItem>
        <SelectItem v-for="role in selectableRoles" :key="role.id" :value="String(role.id)">
          {{ role.name }}
        </SelectItem>
      </SelectGroup>
    </SelectContent>
  </Select>
</template>

<script setup>
import { computed } from 'vue'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select'

const DEFAULT_VALUE = 'default'

const props = defineProps({
  modelValue: { type: Number, default: null },
  roles: { type: Array, default: () => [] },
  ariaLabel: { type: String, default: '' },
  id: { type: String, default: undefined }
})

const emit = defineEmits(['update:modelValue'])

const selectedValue = computed(() =>
  props.modelValue == null ? DEFAULT_VALUE : String(props.modelValue)
)
const selectableRoles = computed(() => props.roles.filter((role) => role.name !== 'Admin'))

const onValueChange = (value) => {
  emit('update:modelValue', value === DEFAULT_VALUE ? null : Number(value))
}
</script>
