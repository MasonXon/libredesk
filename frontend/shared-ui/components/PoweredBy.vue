<script setup>
import { computed } from 'vue'

const props = defineProps({
  brandName: { type: String, default: '' },
  label: { type: String, default: '' },
  href: { type: String, default: '' }
})

// No hard-coded fallback: callers pass the resolved brand name, and a missing
// name hides the name instead of leaking the product name into the UI.
const displayName = computed(() => props.brandName || '')
</script>

<template>
  <a
    v-if="displayName || label"
    :href="href || 'https://libredesk.io/'"
    class="group rounded-sm text-center text-xs font-normal text-muted-foreground no-underline focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
    target="_blank"
    rel="noopener noreferrer"
  >
    {{ label || $t('helpCenter.poweredBy') }}
    <span
      v-if="displayName"
      class="transition-colors duration-150 can-hover:group-hover:text-foreground group-focus-visible:text-foreground motion-reduce:transition-none"
      >{{ displayName }}</span
    >
  </a>
</template>
