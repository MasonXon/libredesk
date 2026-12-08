<template>
  <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1">
    <span v-for="email in recipients" :key="email" :class="CHIP_CLASS">
      {{ email }}
      <button
        type="button"
        class="text-muted-foreground transition-colors hover:text-foreground"
        :aria-label="t('globals.terms.remove')"
        @click="remove(email)"
      >
        <X class="size-3" />
      </button>
    </span>
    <span v-if="!recipients.length" class="font-mono text-[11px] text-muted-foreground">
      {{ t('replyBox.emailAddresess') }}
    </span>
    <slot />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { X } from 'lucide-vue-next'

const CHIP_CLASS =
  'inline-flex items-center gap-1 rounded-full border border-border bg-surface-2 px-2 py-0.5 font-mono text-[11px] text-ink'

const props = defineProps({
  modelValue: { type: String, default: '' }
})
const emit = defineEmits(['update:modelValue', 'change'])

const { t } = useI18n()

const recipients = computed(() =>
  props.modelValue
    .split(',')
    .map((email) => email.trim())
    .filter(Boolean)
)

const remove = (email) => {
  emit('update:modelValue', recipients.value.filter((recipient) => recipient !== email).join(', '))
  emit('change')
}
</script>
