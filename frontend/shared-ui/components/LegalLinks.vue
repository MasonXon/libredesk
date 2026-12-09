<template>
  <nav class="flex flex-wrap justify-center gap-3 text-xs text-muted-foreground">
    <a
      v-for="link in LEGAL_LINKS"
      :key="link.key"
      :href="link.href"
      target="_blank"
      rel="noopener noreferrer"
      class="rounded-sm transition-colors duration-150 can-hover:hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring motion-reduce:transition-none"
    >
      {{ $t(link.labelKey, link.label) }}
    </a>
  </nav>
</template>

<script setup>
import { LEGAL_LINKS } from '@shared-ui/constants/legal.js'
</script>
