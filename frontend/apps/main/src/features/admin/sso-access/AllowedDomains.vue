<template>
  <p class="mb-5 text-sm text-muted-foreground">{{ $t('ssoAccess.whitelistDescription') }}</p>

  <form
    class="mb-5 grid max-w-xl gap-3 sm:grid-cols-[minmax(0,1fr)_200px_auto] sm:items-end"
    @submit.prevent="addDomain"
  >
    <div class="grid gap-1.5">
      <Label for="sso-allowed-domain">{{ $t('ssoAccess.domain') }}</Label>
      <Input
        id="sso-allowed-domain"
        v-model="domain"
        :placeholder="$t('ssoAccess.domainPlaceholder')"
        :aria-label="$t('ssoAccess.domain')"
      />
    </div>
    <div class="grid gap-1.5">
      <Label for="sso-allowed-domain-role">{{ $t('ssoAccess.agentRole') }}</Label>
      <AgentRoleSelect
        id="sso-allowed-domain-role"
        v-model="newRole"
        :roles="roles"
        :aria-label="$t('ssoAccess.agentRole')"
      />
    </div>
    <Button type="submit" :disabled="!canSubmit">
      {{ $t('ssoAccess.addDomain') }}
    </Button>
  </form>
  <p class="mb-5 max-w-xl text-xs text-muted-foreground">{{ $t('ssoAccess.agentRoleHint') }}</p>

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
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@main/components/datatable/DataTable.vue'
import { Button } from '@shared-ui/components/ui/button'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label/index.js'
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
import AgentRoleSelect from '@main/features/admin/sso-access/AgentRoleSelect.vue'

defineProps({
  domains: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const emit = defineEmits(['changed'])
const { t } = useI18n()
const emitter = useEmitter()
const domain = ref('')
const roles = ref([])
const newRole = ref(null)
const isSubmitting = ref(false)
const deleteTarget = ref(null)
const deleteOpen = ref(false)
const isDeleting = ref(false)

const canSubmit = computed(() => domain.value.trim() !== '' && !isSubmitting.value)

const columns = createColumns(t, {
  roles,
  onDelete: (row) => {
    deleteTarget.value = row
    deleteOpen.value = true
  },
  onToggleRequireEmailVerified: (row, checked) => {
    toggleRequireEmailVerified(row, checked)
  },
  onChangeRole: (row, roleId) => {
    changeRole(row, roleId)
  }
})

onMounted(async () => {
  try {
    const resp = await api.getRoles()
    roles.value = resp.data.data
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
})

const setDeleteOpen = (open) => {
  deleteOpen.value = open
}

const addDomain = async () => {
  if (!canSubmit.value) return
  try {
    isSubmitting.value = true
    await api.createSSOAccessAllowedDomain(domain.value.trim(), true, newRole.value)
    domain.value = ''
    newRole.value = null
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
    await api.updateSSOAccessAllowedDomain(row.id, checked, row.role_id ?? null)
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

const changeRole = async (row, roleId) => {
  try {
    await api.updateSSOAccessAllowedDomain(row.id, row.require_email_verified, roleId)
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
  const target = deleteTarget.value
  if (!target) return
  try {
    isDeleting.value = true
    await api.deleteSSOAccessAllowedDomain(target.id)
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
    setDeleteOpen(false)
    deleteTarget.value = null
  }
}
</script>
