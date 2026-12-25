<template>
  <div data-message-text-body class="whitespace-pre-wrap break-words">
    <template v-for="(segment, index) in segments" :key="index">
      <template v-if="segment.type === 'text'">{{ segment.text }}</template>
      <a
        v-else-if="segment.type === 'link'"
        :href="segment.href"
        target="_blank"
        rel="noopener noreferrer"
        class="underline break-all"
      >
        {{ segment.label }}
      </a>
      <template v-else-if="segment.type === 'image'">
        <a
          v-if="!failedImages.has(index)"
          :href="segment.src"
          target="_blank"
          rel="noopener noreferrer"
          class="my-2 inline-block max-w-full align-top"
        >
          <img
            :src="renderedImageURL(segment.src)"
            :alt="segment.alt"
            loading="lazy"
            decoding="async"
            referrerpolicy="no-referrer"
            class="inline-image max-w-full rounded"
            @error="markImageFailed(index)"
          />
        </a>
        <a
          v-else
          :href="segment.src"
          target="_blank"
          rel="noopener noreferrer"
          class="underline break-all"
        >
          {{ segment.alt || segment.src }}
        </a>
      </template>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { imageProxyURL, parseTextBody } from '@shared-ui/utils/messageBody.js'
import { trimTextEdges } from '@shared-ui/utils/messageTrim.js'

const props = defineProps({
  content: {
    type: String,
    default: ''
  },
  surface: {
    type: String,
    default: 'agent',
    validator: (value) => ['agent', 'portal', 'widget'].includes(value)
  }
})

const failedImages = ref(new Set())
const segments = computed(() => parseTextBody(trimTextEdges(props.content)))
const imageProxyPath = computed(() => {
  if (props.surface === 'agent') return '/api/v1/link-previews/image'
  if (props.surface === 'portal') return '/api/v1/portal/link-previews/image'
  return ''
})

watch(
  () => props.content,
  () => {
    failedImages.value = new Set()
  }
)

const renderedImageURL = (src) => imageProxyURL(src, imageProxyPath.value)
const markImageFailed = (index) => {
  const next = new Set(failedImages.value)
  next.add(index)
  failedImages.value = next
}
</script>
