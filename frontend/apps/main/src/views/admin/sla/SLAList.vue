<template>
  <LoadingOverlay :loading="isLoading" reserve-height>
    <AdminToolbar v-model:search="searchTerm" searchable class="mb-5">
      <template #actions>
        <router-link :to="{ name: 'new-sla' }">
          <Button>
            {{ t('sla.new') }}
          </Button>
        </router-link>
      </template>
    </AdminToolbar>

    <Card class="mb-5">
      <CardHeader>
        <CardTitle class="text-base">{{ t('sla.priorityMappingTitle') }}</CardTitle>
        <CardDescription>{{ t('sla.priorityMappingDescription') }}</CardDescription>
      </CardHeader>
      <CardContent>
        <div class="grid gap-2">
          <div
            v-for="priority in priorities"
            :key="priority.id"
            class="flex items-center justify-between gap-4 rounded-md border border-border px-3 py-2"
          >
            <div class="flex min-w-0 items-center gap-2">
              <PriorityMarker :priority="priority.name" :tooltip="false" />
              <span class="truncate text-sm font-medium">{{ localizePriority(t, priority.name) }}</span>
            </div>
            <Select
              :model-value="priority.sla_policy_id ? String(priority.sla_policy_id) : 'none'"
              :disabled="savingPriorityID === priority.id"
              @update:model-value="setPrioritySLA(priority, $event)"
            >
              <SelectTrigger class="h-8 w-52 shrink-0">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">{{ t('sla.priorityMappingNoPolicy') }}</SelectItem>
                <SelectItem v-for="sla in slas" :key="sla.id" :value="String(sla.id)">
                  {{ sla.name }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>
          <p v-if="!priorities.length" class="py-2 text-sm text-muted-foreground">
            {{ t('globals.messages.notFound') }}
          </p>
        </div>
      </CardContent>
    </Card>

    <div>
      <DataTable
        v-model:search="searchTerm"
        :searchable="false"
        :columns="createColumns(t)"
        :data="slas"
        :loading="isLoading"
      />
    </div>
  </LoadingOverlay>
</template>

<script setup>
import AdminToolbar from '@main/layouts/admin/AdminToolbar.vue'

import { ref, onMounted, onUnmounted } from 'vue'
import DataTable from '@main/components/datatable/DataTable.vue'
import { createColumns } from '@/features/admin/sla/dataTableColumns.js'
import { Button } from '@shared-ui/components/ui/button'
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@shared-ui/components/ui/card'
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem
} from '@shared-ui/components/ui/select'
import PriorityMarker from '@main/features/conversation/PriorityMarker.vue'
import { localizePriority } from '@main/utils/conversationLabels'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useEmitter } from '@/composables/useEmitter'
import { useI18n } from 'vue-i18n'
import LoadingOverlay from '@main/components/layout/LoadingOverlay.vue'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import api from '@/api'

const searchTerm = ref('')
const { t } = useI18n()
const slas = ref([])
const priorities = ref([])
const savingPriorityID = ref(null)
const isLoading = ref(false)
const emit = useEmitter()

onMounted(() => {
  fetchAll()
  emit.on(EMITTER_EVENTS.REFRESH_LIST, refreshList)
})

onUnmounted(() => {
  emit.off(EMITTER_EVENTS.REFRESH_LIST, refreshList)
})

const refreshList = (data) => {
  if (data?.model === 'sla') fetchAll()
}

const showError = (error) => {
  emit.emit(EMITTER_EVENTS.SHOW_TOAST, {
    variant: 'destructive',
    description: handleHTTPError(error).message
  })
}

const fetchAll = async () => {
  try {
    isLoading.value = true
    const [slaResponse, priorityResponse] = await Promise.all([
      api.getAllSLAs(),
      api.getPriorities()
    ])
    slas.value = slaResponse.data.data
    priorities.value = priorityResponse.data.data
  } catch (error) {
    showError(error)
  } finally {
    isLoading.value = false
  }
}

const setPrioritySLA = async (priority, value) => {
  const previous = priority.sla_policy_id
  const slaPolicyID = value === 'none' ? null : Number(value)
  priority.sla_policy_id = slaPolicyID
  savingPriorityID.value = priority.id
  try {
    const response = await api.updatePriority(priority.id, { sla_policy_id: slaPolicyID })
    Object.assign(priority, response.data.data)
    emit.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    priority.sla_policy_id = previous
    showError(error)
  } finally {
    savingPriorityID.value = null
  }
}
</script>
