<template>
  <a
    v-if="preview.kind === 'image'"
    :href="preview.url"
    target="_blank"
    rel="noopener noreferrer"
    class="block w-fit max-w-full overflow-hidden rounded-lg border border-border bg-surface-2 transition-colors hover:bg-accent/60"
  >
    <img
      v-if="!imageFailed"
      :src="imagePreviewURL(preview.url)"
      loading="lazy"
      decoding="async"
      referrerpolicy="no-referrer"
      class="max-h-64 max-w-full rounded"
      @error="imageFailed = true"
    />
    <span v-else class="block px-3 py-2 text-xs underline break-all">{{ displayHost }}</span>
  </a>

  <a
    v-else
    :href="preview.url"
    target="_blank"
    rel="noopener noreferrer"
    class="flex max-w-full overflow-hidden rounded-lg border border-border bg-surface-2 transition-colors hover:bg-accent/60"
  >
    <div class="min-w-0 flex-1 px-3 py-2">
      <div class="mb-1 flex items-center gap-1.5 text-[11px] text-muted-foreground">
        <img
          v-if="preview.favicon_url && !faviconFailed"
          :src="imagePreviewURL(preview.favicon_url)"
          alt=""
          loading="lazy"
          decoding="async"
          referrerpolicy="no-referrer"
          class="size-3.5 shrink-0 rounded-sm"
          @error="faviconFailed = true"
        />
        <span class="truncate">{{ preview.site_name || displayHost }}</span>
      </div>
      <div v-if="preview.title" class="line-clamp-2 text-sm font-medium leading-snug">
        {{ preview.title }}
      </div>
      <div
        v-if="preview.description"
        class="mt-1 line-clamp-2 text-xs leading-snug text-muted-foreground"
      >
        {{ preview.description }}
      </div>
    </div>
    <img
      v-if="preview.image_url && !imageFailed"
      :src="imagePreviewURL(preview.image_url)"
      alt=""
      loading="lazy"
      decoding="async"
      referrerpolicy="no-referrer"
      class="h-24 w-32 shrink-0 border-l border-border object-cover"
      @error="imageFailed = true"
    />
  </a>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { linkPreviewImageUrl } from '@main/api'

const props = defineProps({
  preview: {
    type: Object,
    required: true
  },
  surface: {
    type: String,
    default: 'agent',
    validator: (value) => ['agent', 'portal'].includes(value)
  }
})

const imageFailed = ref(false)
const faviconFailed = ref(false)

watch(
  () => props.preview,
  () => {
    imageFailed.value = false
    faviconFailed.value = false
  }
)

const imagePreviewURL = (url) => linkPreviewImageUrl(url, { portal: props.surface === 'portal' })
const displayHost = computed(() => {
  try {
    return new URL(props.preview.url).hostname
  } catch {
    return props.preview.url
  }
})
</script>
