<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <div class="mb-5 flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0 space-y-2">
        <CustomBreadcrumb :links="breadcrumbLinks" />
        <p class="text-sm text-muted-foreground">
          {{ $t('admin.integrations.history.description') }}
        </p>
      </div>
      <Button type="button" variant="outline" :disabled="isLoading" @click="fetchLogs">
        <RefreshCw class="mr-2 size-4" :class="{ 'animate-spin': isLoading }" aria-hidden="true" />
        {{ $t('admin.integrations.history.refresh') }}
      </Button>
    </div>

    <div class="w-full overflow-x-auto">
      <SimpleTable
        :headers="[
          $t('admin.integrations.history.column.time'),
          $t('admin.integrations.history.column.status'),
          $t('admin.integrations.history.column.event'),
          $t('admin.integrations.history.column.target'),
          $t('admin.integrations.history.column.message'),
          $t('admin.integrations.history.column.duration')
        ]"
        :keys="['created_at', 'status', 'event', 'target', 'message', 'duration_ms']"
        :data="logs"
        :showDelete="false"
        :loading="isLoading"
        :skeletonRows="10"
      >
        <template #cell-created_at="{ value }">
          <TableDate :value="value" />
        </template>
        <template #cell-status="{ value, item }">
          <div class="flex flex-col items-start gap-0.5">
            <Badge :variant="statusVariant(value)">
              {{ $t(`admin.integrations.history.status.${value}`) }}
            </Badge>
            <span v-if="item.http_status" class="text-xs text-muted-foreground">
              {{ $t(historyHTTPStatusKey(item), { status: item.http_status }) }}
            </span>
          </div>
        </template>
        <template #cell-event="{ item }">
          <div class="flex flex-col gap-0.5">
            <span class="font-medium">{{ item.event || '—' }}</span>
            <span class="text-xs text-muted-foreground">
              {{ $t(`admin.integrations.history.source.${item.source}`) }}
            </span>
          </div>
        </template>
        <template #cell-target="{ item }">
          <span v-if="item.repo" class="font-mono text-xs">
            {{ item.repo }}<template v-if="item.issue_number">#{{ item.issue_number }}</template>
          </span>
          <span v-else class="text-muted-foreground">—</span>
        </template>
        <template #cell-message="{ value }">
          <span v-if="value" class="text-muted-foreground">{{ value }}</span>
          <span v-else class="text-muted-foreground">—</span>
        </template>
        <template #cell-duration_ms="{ value }">
          <span class="font-mono text-xs tabular-nums">
            {{ value ? `${value} ms` : '—' }}
          </span>
        </template>
      </SimpleTable>
    </div>

    <PaginationBar
      class="-mx-6 sm:-mx-8 -mb-6 sm:-mb-8 px-6 sm:px-8"
      v-model:page="page"
      v-model:per-page="perPage"
      :total-pages="totalPages"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { RefreshCw } from 'lucide-vue-next'
import api from '@/api'
import SimpleTable from '@main/components/table/SimpleTable.vue'
import TableDate from '@main/components/table/TableDate.vue'
import PaginationBar from '@main/components/pagination/PaginationBar.vue'
import { Badge } from '@shared-ui/components/ui/badge'
import { Button } from '@shared-ui/components/ui/button'
import { CustomBreadcrumb } from '@shared-ui/components/ui/breadcrumb'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import { clampHistoryPage, historyHTTPStatusKey } from '@/utils/integrationHistory.js'

const props = defineProps({
  id: {
    type: String,
    required: true
  }
})

const route = useRoute()
const { t } = useI18n()
const emitter = useEmitter()
const provider = computed(() => route.meta.provider)
const integration = ref(null)
const logs = ref([])
const page = ref(1)
const perPage = ref(30)
const totalPages = ref(0)
const isLoading = ref(false)
let suppressFetch = false

const setPageSilently = (value) => {
  suppressFetch = true
  page.value = value
  nextTick(() => {
    suppressFetch = false
  })
}

const breadcrumbLinks = computed(() => [
  {
    path: `${provider.value}-integration-list`,
    label: t('admin.integrations.list')
  },
  {
    label: integration.value?.name || t('admin.integrations.edit')
  },
  {
    label: t('admin.integrations.history')
  }
])

const statusVariant = (status) => {
  if (status === 'success') return 'success'
  if (status === 'failed') return 'destructive'
  return 'secondary'
}

const showError = (error) => {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
    variant: 'destructive',
    description: handleHTTPError(error).message
  })
}

const fetchIntegration = async () => {
  try {
    const resp = await api.getIntegration(props.id)
    integration.value = resp.data.data
  } catch (error) {
    showError(error)
  }
}

const fetchLogs = async () => {
  try {
    isLoading.value = true
    const resp = await api.getIntegrationHistory(props.id, {
      page: page.value,
      page_size: perPage.value
    })
    const data = resp.data.data
    const total = data.total_pages || 0
    totalPages.value = total
    logs.value = data.results || []
    const clamped = clampHistoryPage(page.value, total)
    if (clamped !== page.value) {
      page.value = clamped
      return
    }
  } catch (error) {
    logs.value = []
    totalPages.value = 0
    if (page.value !== 1) setPageSilently(1)
    showError(error)
  } finally {
    isLoading.value = false
  }
}

watch([page, perPage], () => {
  if (!suppressFetch) fetchLogs()
})

onMounted(() => {
  fetchIntegration()
  fetchLogs()
})
</script>
