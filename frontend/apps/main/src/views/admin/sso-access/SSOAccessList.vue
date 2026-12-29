<template>
  <LoadingOverlay :loading="isLoading" reserve-height>
    <Tabs v-model="activeTab" default-value="pending">
      <AdminToolbar v-model:search="searchTerm" :searchable="activeTab === 'pending'" class="mb-5">
        <template #left>
          <TabsList class="w-max justify-start">
            <TabsTrigger value="pending">{{ $t('ssoAccess.tabPending') }}</TabsTrigger>
            <TabsTrigger value="approved">{{ $t('ssoAccess.tabApproved') }}</TabsTrigger>
            <TabsTrigger value="whitelist">{{ $t('ssoAccess.tabWhitelist') }}</TabsTrigger>
          </TabsList>
        </template>
      </AdminToolbar>

      <p class="mb-5 text-sm text-muted-foreground">{{ $t('ssoAccess.description') }}</p>

      <TabsContent value="pending">
        <DataTable
          v-model:search="searchTerm"
          :searchable="false"
          :columns="columns"
          :data="requests"
          :emptyText="$t('ssoAccess.empty')"
          :loading="isLoading"
        />
      </TabsContent>

      <TabsContent value="approved">
        <ApprovedList :requests="approvedRequests" :loading="isLoading" />
      </TabsContent>

      <TabsContent value="whitelist">
        <AllowedDomains :domains="allowedDomains" :loading="isLoading" @changed="loadActiveTab" />
      </TabsContent>
    </Tabs>

    <ReviewDialog
      v-if="reviewTarget"
      v-model:open="reviewOpen"
      :request="reviewTarget"
      @reviewed="loadActiveTab"
    />

    <AlertDialog v-if="rejectTarget" :open="rejectOpen" @update:open="setRejectOpen">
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
          <AlertDialogAction variant="destructive" :disabled="isRejecting" @click="rejectRequest">
            {{ $t('ssoAccess.reject') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </LoadingOverlay>
</template>

<script setup>
import { onMounted, ref, watch } from 'vue'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@shared-ui/components/ui/tabs'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import api from '@main/api'
import { createColumns } from '@main/features/admin/sso-access/dataTableColumns.js'
import ReviewDialog from '@main/features/admin/sso-access/ReviewDialog.vue'
import ApprovedList from '@main/features/admin/sso-access/ApprovedList.vue'
import AllowedDomains from '@main/features/admin/sso-access/AllowedDomains.vue'

const { t } = useI18n()
const emitter = useEmitter()
const activeTab = ref('pending')
const requests = ref([])
const approvedRequests = ref([])
const allowedDomains = ref([])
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
}

const columns = createColumns(t, {
  onReview: openReview,
  onReject: openReject
})

const loadActiveTab = async () => {
  try {
    isLoading.value = true
    if (activeTab.value === 'approved') {
      const response = await api.getApprovedSSOAccessRequests()
      approvedRequests.value = response?.data?.data || []
    } else if (activeTab.value === 'whitelist') {
      const response = await api.getSSOAccessAllowedDomains()
      allowedDomains.value = response?.data?.data || []
    } else {
      const response = await api.getSSOAccessRequests()
      requests.value = response?.data?.data || []
    }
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
  const target = rejectTarget.value
  if (!target) return
  try {
    isRejecting.value = true
    await api.rejectSSOAccessRequest(target.id)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('ssoAccess.rejected')
    })
    await loadActiveTab()
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isRejecting.value = false
    setRejectOpen(false)
    rejectTarget.value = null
  }
}

watch(activeTab, loadActiveTab)
onMounted(loadActiveTab)
</script>
