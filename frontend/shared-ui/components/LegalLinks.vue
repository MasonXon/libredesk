<template>
  <nav class="flex flex-wrap items-center justify-center gap-2 text-xs text-muted-foreground">
    <template v-for="(link, i) in LEGAL_LINKS" :key="link.key">
      <a
        :href="link.href"
        target="_blank"
        rel="noopener noreferrer"
        class="rounded-sm transition-colors duration-150 can-hover:hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring motion-reduce:transition-none"
      >
        {{ $t(link.labelKey, link.label) }}
      </a>
      <span v-if="i < LEGAL_LINKS.length - 1" aria-hidden="true" class="select-none">/</span>
    </template>
  </nav>
</template>

<script setup>
import { LEGAL_LINKS } from '@shared-ui/constants/legal.js'
</script>
