<template>
  <div
    v-if="results.length"
    @mousedown.prevent
    class="mt-1 w-full rounded-md border bg-popover p-1 text-popover-foreground"
    :class="inline ? 'relative shadow-sm' : 'absolute z-50 shadow-md'"
  >
    <ul class="max-h-60 overflow-y-auto" role="listbox">
      <li
        v-for="(contact, index) in results"
        :key="contact.id"
        @click="emit('select', contact)"
        role="option"
        :aria-selected="index === highlightedIndex"
        class="relative flex cursor-pointer select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none transition-colors duration-200"
        :class="
          index === highlightedIndex
            ? 'bg-accent text-accent-foreground'
            : 'hover:bg-accent hover:text-accent-foreground'
        "
      >
        <slot :contact="contact" />
      </li>
    </ul>
  </div>
</template>

<script setup>
defineProps({
  results: { type: Array, required: true },
  highlightedIndex: { type: Number, required: true },
  inline: { type: Boolean, default: false }
})
const emit = defineEmits(['select'])
</script>
