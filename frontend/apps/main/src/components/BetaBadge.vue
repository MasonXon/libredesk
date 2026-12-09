<template>
  <Badge
    variant="outline"
    class="shrink-0 rounded-full border-warning/40 bg-warning-soft px-1.5 py-0.5 text-[10px] font-semibold uppercase leading-none tracking-[0.04em] text-warning"
  >
    <slot />
  </Badge>
</template>

<script setup>
import { Badge } from '@shared-ui/components/ui/badge'
</script>
