<template>
  <div
    class="flex shrink-0 flex-wrap items-start justify-between gap-x-3 gap-y-2 px-2.5 pb-2 pt-2.5"
  >
    <div class="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-3 gap-y-1">
      <h1 class="min-w-0 truncate text-xl font-semibold leading-tight tracking-[-0.025em] text-ink">
        {{ title }}
      </h1>
      <p
        v-if="stats.length"
        class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 text-xs text-muted-foreground"
      >
        <span
          v-for="stat in stats"
          :key="stat.label"
          class="inline-flex items-baseline gap-1 whitespace-nowrap"
        >
          <span>{{ stat.label }}</span>
          <span class="title-stat">
            {{ stat.value }}
          </span>
        </span>
      </p>
      <p v-if="$slots.description" class="text-xs text-muted-foreground">
        <slot name="description" />
      </p>
      <p v-else-if="description" class="text-xs text-muted-foreground">
        {{ description }}
      </p>
    </div>

    <div
      v-if="$slots.actions || actionLabel"
      class="flex min-h-8 min-w-0 max-w-full shrink-0 flex-wrap items-center justify-end gap-2"
    >
      <slot name="actions" />
      <Button
        v-if="actionLabel"
        type="button"
        size="sm"
        class="h-8 shrink-0 gap-1.5 px-2.5 text-xs"
        @click="$emit('action')"
      >
        <component :is="actionIcon" v-if="actionIcon" class="size-3.5" aria-hidden="true" />
        {{ actionLabel }}
      </Button>
    </div>
  </div>
</template>

<script setup>
import { Button } from '@shared-ui/components/ui/button'

defineProps({
  title: { type: String, required: true },
  description: { type: String, default: '' },
  stats: { type: Array, default: () => [] },
  actionLabel: { type: String, default: '' },
  actionIcon: { type: [Object, Function], default: null }
})

defineEmits(['action'])
</script>
