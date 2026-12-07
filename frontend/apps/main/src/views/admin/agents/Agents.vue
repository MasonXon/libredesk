<template>
  <AdminSplitLayout>
    <template #content>
      <router-view></router-view>
    </template>

    <template #help>
      <p>{{ $t('admin.agent.help') }}</p>
      <div v-if="teamStats.length" class="space-y-1.5 border-t border-border/60 pt-3">
        <p class="font-medium text-foreground">{{ $t('admin.agent.teamStats') }}</p>
        <ul class="space-y-1">
          <li
            v-for="team in teamStats"
            :key="team.id"
            class="flex items-baseline justify-between gap-3"
          >
            <span class="min-w-0 truncate">
              {{ team.emoji ? `${team.emoji} ` : '' }}{{ team.name }}
            </span>
            <span class="shrink-0 tabular-nums text-foreground">{{ team.members }}</span>
          </li>
        </ul>
      </div>
    </template>
  </AdminSplitLayout>
</template>

<script setup>
import AdminSplitLayout from '@/layouts/admin/AdminSplitLayout.vue'

import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import api from '@/api'

defineOptions({ name: 'AdminAgents' })

const route = useRoute()
const emitter = useEmitter()
const teamStats = ref([])

// Member counts change whenever an agent is saved or a team is removed, so the
// summary refreshes with the list instead of going stale on the help pane.
const getTeamStats = async () => {
  try {
    const response = await api.getTeamStats()
    teamStats.value = response?.data?.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
}

const refreshHandler = (event) => {
  if (event?.model === 'agent' || event?.model === 'team') getTeamStats()
}

watch(
  () => route.name,
  (name) => {
    if (name === 'agent-list') getTeamStats()
  }
)

onMounted(() => {
  getTeamStats()
  emitter.on(EMITTER_EVENTS.REFRESH_LIST, refreshHandler)
})

onUnmounted(() => {
  emitter.off(EMITTER_EVENTS.REFRESH_LIST, refreshHandler)
})
</script>
