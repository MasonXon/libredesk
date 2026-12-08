<template>
  <section class="border-b border-border px-3 py-2.5 last:border-b-0">
    <div v-if="title || $slots.action" class="mb-2 flex items-center justify-between gap-2">
      <h3 class="shrink-0 whitespace-nowrap text-xs font-bold uppercase tracking-[0.04em] text-muted-foreground">{{ title }}</h3>
      <slot name="action" />
    </div>
    <slot />
  </section>
</template>

<script setup>
defineProps({
  title: {
    type: String,
    default: ''
  }
})
</script>
