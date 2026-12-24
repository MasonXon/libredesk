<template>
  <LoadingOverlay :loading="isLoading" reserve-height>
    <Tabs v-model="view">
      <AdminToolbar v-model:search="searchTerm" searchable class="mb-5">
        <template #left>
          <TabsList class="w-max justify-start">
            <TabsTrigger value="table">
              {{ $t('admin.agent.teamView.table') }}
            </TabsTrigger>
            <TabsTrigger value="teams">
              {{ $t('admin.agent.teamView.byTeam') }}
            </TabsTrigger>
          </TabsList>
        </template>
        <template #actions>
          <Importer
            entity-key="globals.terms.agent"
            :upload-fn="api.importAgents"
            :get-status-fn="api.getAgentImportStatus"
            @import-complete="getData"
          >
            <template #csv-example>
              <div
                class="bg-muted p-3 rounded-md text-xs font-mono overflow-x-auto leading-relaxed"
              >
                <div>first_name,last_name,email,roles,teams</div>
                <div>John,Doe,john@example.com,Agent,Sales</div>
                <div>Jane,Smith,jane@example.com,Admin,Support</div>
                <div>Bob,Test,bob@example.com,"Agent,Admin",Support</div>
              </div>
              <p class="text-xs mt-2 text-muted-foreground">
                {{ $t('importer.agentCaseSensitiveNote') }}
              </p>
            </template>
          </Importer>
          <router-link :to="{ name: 'new-agent' }">
            <Button>{{ $t('agent.new') }}</Button>
          </router-link>
        </template>
      </AdminToolbar>
      <TabsContent value="table">
        <DataTable
          v-model:search="searchTerm"
          :searchable="false"
          :columns="columns"
          :data="data"
          :loading="isLoading"
        />
      </TabsContent>
      <TabsContent value="teams">
        <TeamAgentsView
          :groups="teamGroups.groups"
          :unassigned="teamGroups.unassigned"
          :columns="columns"
          :loading="isLoading"
        />
      </TabsContent>
    </Tabs>
  </LoadingOverlay>
</template>

<script setup>
import AdminToolbar from '@main/layouts/admin/AdminToolbar.vue'

import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useStorage } from '@vueuse/core'
import { createColumns } from '@/features/admin/agents/dataTableColumns.js'
import { groupAgentsByTeam } from '@/features/admin/agents/teamGroups.js'
import TeamAgentsView from '@/features/admin/agents/TeamAgentsView.vue'
import { Button } from '@shared-ui/components/ui/button'
import DataTable from '@/components/datatable/DataTable.vue'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import LoadingOverlay from '@/components/layout/LoadingOverlay.vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@shared-ui/components/ui/tabs'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import { useI18n } from 'vue-i18n'
import Importer from '@/components/importer/Importer.vue'
import api from '@/api'

const isLoading = ref(false)
const searchTerm = ref('')
const { t } = useI18n()
const columns = createColumns(t)
const data = ref([])
const teamStats = ref([])
const emitter = useEmitter()
const view = useStorage('admin-agents-view', 'teams')

if (view.value !== 'table' && view.value !== 'teams') {
  view.value = 'teams'
}

const teamGroups = computed(() => groupAgentsByTeam(data.value, teamStats.value, searchTerm.value))

const refreshHandler = (event) => {
  if (event?.model === 'agent') {
    getData()
    getTeamStats()
  } else if (event?.model === 'team') {
    getTeamStats()
  }
}

onMounted(() => {
  getData()
  getTeamStats()
  emitter.on(EMITTER_EVENTS.REFRESH_LIST, refreshHandler)
})

onUnmounted(() => {
  emitter.off(EMITTER_EVENTS.REFRESH_LIST, refreshHandler)
})

const getData = async () => {
  try {
    isLoading.value = true
    const response = await api.getUsers()
    data.value = response?.data?.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
}

const getTeamStats = async () => {
  try {
    const response = await api.getTeamStats()
    teamStats.value = response?.data?.data || []
  } catch (error) {
    teamStats.value = []
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
}
</script>
