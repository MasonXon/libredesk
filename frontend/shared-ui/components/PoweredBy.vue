<script setup>
import { computed } from 'vue'

const props = defineProps({
  brandName: { type: String, default: '' }
})

const displayName = computed(() => props.brandName || 'libredesk')
</script>

<template>
  <a
    href="https://libredesk.io/"
    class="group rounded-sm text-center text-xs font-normal text-muted-foreground no-underline focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
    target="_blank"
    rel="noopener noreferrer"
  >
    {{ $t('helpCenter.poweredBy') }}
    <span
      class="transition-colors duration-150 can-hover:group-hover:text-foreground group-focus-visible:text-foreground motion-reduce:transition-none"
      >{{ displayName }}</span
    >
  </a>
</template>
