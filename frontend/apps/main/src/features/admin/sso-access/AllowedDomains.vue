<template>
  <p class="mb-5 text-sm text-muted-foreground">{{ $t('ssoAccess.whitelistDescription') }}</p>

  <form class="mb-5 flex max-w-md flex-col gap-3" @submit.prevent="addDomain">
    <div class="flex items-center gap-2">
      <Input
        v-model="domain"
        :placeholder="$t('ssoAccess.domainPlaceholder')"
        :aria-label="$t('ssoAccess.domain')"
      />
      <Button type="submit" :disabled="!canSubmit">
        {{ $t('ssoAccess.addDomain') }}
      </Button>
    </div>
    <div class="flex items-center gap-2">
      <Checkbox
        id="sso-access-require-email-verified"
        :checked="requireEmailVerified"
        @update:checked="requireEmailVerified = $event"
      />
      <Label for="sso-access-require-email-verified">{{ $t('ssoAccess.requireEmailVerified') }}</Label>
    </div>
  </form>

  <DataTable
    :searchable="false"
    :columns="columns"
    :data="domains"
    :emptyText="$t('ssoAccess.whitelistEmpty')"
    :loading="loading"
  />

  <AlertDialog v-if="deleteTarget" :open="deleteOpen" @update:open="setDeleteOpen">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ $t('ssoAccess.deleteDomain') }}</AlertDialogTitle>
        <AlertDialogDescription>
          {{ $t('ssoAccess.deleteDomainConfirm') }}
        </AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel :disabled="isDeleting">
          {{ $t('globals.messages.cancel') }}
        </AlertDialogCancel>
        <AlertDialogAction variant="destructive" :disabled="isDeleting" @click="deleteDomain">
          {{ $t('ssoAccess.deleteDomain') }}
        </AlertDialogAction>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@main/components/datatable/DataTable.vue'
import { Button } from '@shared-ui/components/ui/button'
import { Checkbox } from '@shared-ui/components/ui/checkbox'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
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
import { createColumns } from '@main/features/admin/sso-access/allowedDomainColumns.js'

defineProps({
  domains: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const emit = defineEmits(['changed'])
const { t } = useI18n()
const emitter = useEmitter()
const domain = ref('')
const requireEmailVerified = ref(true)
const isSubmitting = ref(false)
const deleteTarget = ref(null)
const deleteOpen = ref(false)
const isDeleting = ref(false)

const canSubmit = computed(() => domain.value.trim() !== '' && !isSubmitting.value)

const columns = createColumns(t, {
  onDelete: (row) => {
    deleteTarget.value = row
    deleteOpen.value = true
  },
  onToggleRequireEmailVerified: (row, checked) => {
    toggleRequireEmailVerified(row, checked)
  }
})

const setDeleteOpen = (open) => {
  deleteOpen.value = open
  if (!open) deleteTarget.value = null
}

const addDomain = async () => {
  if (!canSubmit.value) return
  try {
    isSubmitting.value = true
    await api.createSSOAccessAllowedDomain(domain.value.trim(), requireEmailVerified.value)
    domain.value = ''
    requireEmailVerified.value = true
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('ssoAccess.domainAdded')
    })
    emit('changed')
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isSubmitting.value = false
  }
}

const toggleRequireEmailVerified = async (row, checked) => {
  try {
    await api.updateSSOAccessAllowedDomain(row.id, checked)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('ssoAccess.domainUpdated')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    emit('changed')
  }
}

const deleteDomain = async () => {
  try {
    isDeleting.value = true
    await api.deleteSSOAccessAllowedDomain(deleteTarget.value.id)
    setDeleteOpen(false)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('ssoAccess.domainDeleted')
    })
    emit('changed')
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isDeleting.value = false
  }
}
</script>
