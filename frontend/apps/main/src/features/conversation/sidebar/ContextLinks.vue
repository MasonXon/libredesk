<template>
  <SidebarGroup v-if="contextLinks.length > 0" :title="t('globals.terms.link')">
    <div class="grid gap-2.5">
      <button
        v-for="app in contextLinks"
        :key="app.id"
        type="button"
        class="block min-w-0 text-left text-[13px] font-semibold hover:text-primary"
        :class="{ 'text-muted-foreground': loadingAppId === app.id }"
        @click="openContextLink(app)"
      >
        <span class="block truncate">{{ app.name }}</span>
        <span class="mt-0.5 block font-mono text-xs font-normal text-muted-foreground">
          {{ t('globals.terms.open') }}
        </span>
      </button>
    </div>
  </SidebarGroup>
</template>

<script setup>
import { computed, ref, onMounted } from 'vue'
import { useConversationStore } from '@/stores/conversation'
import { useI18n } from 'vue-i18n'
import api from '@/api'
import SidebarGroup from '@/features/conversation/sidebar/SidebarGroup.vue'

const conversationStore = useConversationStore()
const conversation = computed(() => conversationStore.current)
const { t } = useI18n()

const contextLinks = ref([])
const loadingAppId = ref(null)

onMounted(async () => {
  try {
    const resp = await api.getActiveContextLinks()
    contextLinks.value = resp.data.data || []
  } catch {
    return
  }
})

const openContextLink = async (app) => {
  const uuid = conversation.value?.uuid
  if (!uuid) return
  try {
    loadingAppId.value = app.id
    const resp = await api.getContextLinkURL(app.id, uuid)
    window.open(resp.data.data, '_blank', 'noopener,noreferrer')
  } catch {
    return
  } finally {
    loadingAppId.value = null
  }
}
</script>
