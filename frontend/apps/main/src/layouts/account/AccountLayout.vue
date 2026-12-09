<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageTitleBar :title="title" :description="description" />
    <div class="min-h-0 flex-1 overflow-y-auto">
      <div class="min-h-full px-2.5 pb-2.5 flex flex-col">
        <router-view class="flex-grow" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PageTitleBar from '@main/components/layout/PageTitleBar.vue'

const route = useRoute()
const { t } = useI18n()

const title = computed(() => {
  const key = route.meta?.titleKey
  if (!key) return ''
  return t(key, route.meta?.titleCount || 1)
})

const description = computed(() =>
  route.meta?.descriptionKey ? t(route.meta.descriptionKey) : ''
)
</script>
