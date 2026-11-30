<template>
  <LoadingOverlay :loading="isLoading" reserve-height>
    <AdminToolbar v-model:search="searchTerm" searchable class="mb-5">
      <template #actions>
        <RouterLink :to="newIntegrationRoute">
          <Button>{{ $t('admin.integrations.new') }}</Button>
        </RouterLink>
      </template>
    </AdminToolbar>
    <div>
      <DataTable
        v-model:search="searchTerm"
        :searchable="false"
        :columns="createColumns(t)"
        :data="integrations"
        :loading="isLoading"
      />
    </div>
  </LoadingOverlay>
</template>

<script setup>
import AdminToolbar from '@main/layouts/admin/AdminToolbar.vue'

import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import DataTable from '@main/components/datatable/DataTable.vue'
import { createColumns } from '@/features/admin/integrations/dataTableColumns.js'
import { Button } from '@shared-ui/components/ui/button'
import { useEmitter } from '@/composables/useEmitter'
import { useI18n } from 'vue-i18n'
import LoadingOverlay from '@main/components/layout/LoadingOverlay.vue'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import api from '@/api'

const route = useRoute()
const provider = computed(() => route.meta.provider)
const integrations = ref([])
const searchTerm = ref('')
const { t } = useI18n()
const isLoading = ref(false)
const emit = useEmitter()

const newIntegrationRoute = computed(() => ({
  name: `new-${provider.value}-integration`
}))

onMounted(() => {
  fetchAll()
  emit.on(EMITTER_EVENTS.REFRESH_LIST, refreshList)
})

onUnmounted(() => {
  emit.off(EMITTER_EVENTS.REFRESH_LIST, refreshList)
})

const refreshList = (data) => {
  if (data?.model === 'integration') fetchAll()
}

const fetchAll = async () => {
  try {
    isLoading.value = true
    const resp = await api.getIntegrations(provider.value)
    integrations.value = resp.data.data
  } finally {
    isLoading.value = false
  }
}
</script>
