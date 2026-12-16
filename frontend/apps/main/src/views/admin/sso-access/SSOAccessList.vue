<template>
  <LoadingOverlay :loading="isLoading" reserve-height>
    <AdminToolbar v-model:search="searchTerm" searchable class="mb-5" />

    <p class="mb-5 text-sm text-muted-foreground">{{ $t('ssoAccess.description') }}</p>

    <DataTable
      v-model:search="searchTerm"
      :searchable="false"
      :columns="columns"
      :data="requests"
      :emptyText="$t('ssoAccess.empty')"
      :loading="isLoading"
    />

    <ReviewDialog
      v-if="reviewTarget"
      v-model:open="reviewOpen"
      :request="reviewTarget"
      @reviewed="getRequests"
    />

    <AlertDialog
      v-if="rejectTarget"
      :open="rejectOpen"
      @update:open="setRejectOpen"
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('ssoAccess.reject') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('ssoAccess.rejectConfirm') }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel :disabled="isRejecting">
            {{ $t('globals.messages.cancel') }}
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            :disabled="isRejecting"
            @click="rejectRequest"
          >
            {{ $t('ssoAccess.reject') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </LoadingOverlay>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AdminToolbar from '@main/layouts/admin/AdminToolbar.vue'
import DataTable from '@main/components/datatable/DataTable.vue'
import LoadingOverlay from '@main/components/layout/LoadingOverlay.vue'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle
} from '@shared-ui/components/ui/alert-dialog'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import api from '@main/api'
import { createColumns } from '@main/features/admin/sso-access/dataTableColumns.js'
import ReviewDialog from '@main/features/admin/sso-access/ReviewDialog.vue'

const { t } = useI18n()
const emitter = useEmitter()
const requests = ref([])
const searchTerm = ref('')
const isLoading = ref(false)
const reviewOpen = ref(false)
const reviewTarget = ref(null)
const rejectOpen = ref(false)
const rejectTarget = ref(null)
const isRejecting = ref(false)

const openReview = (request) => {
  reviewTarget.value = request
  reviewOpen.value = true
}

const openReject = (request) => {
  rejectTarget.value = request
  rejectOpen.value = true
}

const setRejectOpen = (open) => {
  rejectOpen.value = open
  if (!open) rejectTarget.value = null
}

const columns = createColumns(t, {
  onReview: openReview,
  onReject: openReject
})

const getRequests = async () => {
  try {
    isLoading.value = true
    const response = await api.getSSOAccessRequests()
    requests.value = response?.data?.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
}

const rejectRequest = async () => {
  try {
    isRejecting.value = true
    await api.rejectSSOAccessRequest(rejectTarget.value.id)
    setRejectOpen(false)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('ssoAccess.rejected')
    })
    await getRequests()
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isRejecting.value = false
  }
}

onMounted(getRequests)
</script>
