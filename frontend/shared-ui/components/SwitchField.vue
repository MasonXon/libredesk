<script setup>
import { Switch } from '@shared-ui/components/ui/switch'
import { useId } from 'vue'

defineProps({
  title: { type: String, default: '' },
  description: { type: String, default: '' },
  checked: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false }
})

defineEmits(['update:checked'])

const titleId = useId()
const descriptionId = useId()
</script>

<template>
  <div class="flex items-start justify-between gap-4 border-b border-border py-2.5 last:border-b-0">
    <div class="min-w-0">
      <p :id="titleId" class="text-[13px] font-semibold text-ink">{{ title }}</p>
      <p v-if="description" :id="descriptionId" class="mt-1 text-xs text-muted-foreground">{{ description }}</p>
    </div>
    <Switch
      :checked="checked"
      :disabled="disabled"
      :aria-labelledby="titleId"
      :aria-describedby="description ? descriptionId : undefined"
      @update:checked="$emit('update:checked', $event)"
    />
  </div>
</template>
