<template>
  <div class="h-full">
    <div class="flex max-w-2xl flex-col space-y-5 rounded-xl border border-border bg-card p-5">
      <template v-if="isPortal">
        <div class="space-y-1">
          <h2 class="text-base font-semibold text-foreground">{{ $t('account.publicAvatar') }}</h2>
          <p class="text-muted-foreground text-xs">{{ $t('account.changeAvatar') }}</p>
        </div>
        <AvatarUpload
          :src="portalStore.user?.avatar_url || ''"
          :initials="initials"
          :label="$t('globals.messages.upload')"
          :disabled="isSaving"
          @upload="onCropped"
          @remove="removeAvatar"
        />

        <div class="grid gap-3 border-t border-border pt-5 sm:grid-cols-2">
          <div class="space-y-2">
            <Label for="portal-first-name">{{ $t('globals.terms.firstName', 1) }}</Label>
            <Input id="portal-first-name" v-model.trim="firstName" autocomplete="given-name" />
          </div>
          <div class="space-y-2">
            <Label for="portal-last-name">{{ $t('globals.terms.lastName', 1) }}</Label>
            <Input id="portal-last-name" v-model.trim="lastName" autocomplete="family-name" />
          </div>
          <div class="space-y-2 sm:col-span-2">
            <Label for="portal-email">{{ $t('globals.terms.email') }}</Label>
            <Input id="portal-email" :model-value="portalStore.email" disabled />
            <p class="text-xs text-muted-foreground">{{ $t('portal.emailLocked') }}</p>
          </div>
        </div>
      </template>

      <template v-else>
        <div class="space-y-1">
          <h2 class="text-base font-semibold text-foreground">{{ $t('account.publicAvatar') }}</h2>
          <p class="text-muted-foreground text-xs">{{ $t('account.changeAvatar') }}</p>
        </div>
        <AvatarUpload
          :src="userStore.avatar"
          :initials="userStore.getInitials"
          :label="$t('globals.messages.upload')"
          :disabled="isSaving"
          @upload="onCropped"
          @remove="removeAvatar"
        />
      </template>

      <Button class="self-start" @click="saveUser" :isLoading="isSaving" :disabled="!canSave">
        {{ $t('globals.messages.saveChanges') }}
      </Button>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useUserStore } from '../../../stores/user'
import { usePortalStore } from '../../../stores/portal'
import { Button } from '@shared-ui/components/ui/button'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import { AvatarUpload } from '@shared-ui/components/ui/avatar'
import { useEmitter } from '../../../composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { EMITTER_EVENTS } from '../../../constants/emitterEvents.js'
import { useI18n } from 'vue-i18n'
import api from '../../../api'

const emitter = useEmitter()
const { t } = useI18n()
const isSaving = ref(false)
const userStore = useUserStore()
const portalStore = usePortalStore()
const pendingFile = ref(null)

const isPortal = computed(() => portalStore.isContact)
const firstName = ref(portalStore.user?.first_name || '')
const lastName = ref(portalStore.user?.last_name || '')
const initials = computed(() => {
  const name = [firstName.value, lastName.value].filter(Boolean).join(' ')
  if (!name) return portalStore.email.slice(0, 1).toUpperCase()
  const words = name.split(/\s+/).filter(Boolean)
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase()
  return words.slice(0, 2).map((word) => word[0].toUpperCase()).join('')
})

const canSave = computed(() => {
  if (!isPortal.value) return Boolean(pendingFile.value)
  return Boolean(
    pendingFile.value ||
      firstName.value !== (portalStore.user?.first_name || '') ||
      lastName.value !== (portalStore.user?.last_name || '')
  )
})

const onCropped = (file) => {
  if (isSaving.value) return
  pendingFile.value = file
  if (isPortal.value) {
    portalStore.setUser({
      ...portalStore.user,
      avatar_url: URL.createObjectURL(file)
    })
  } else {
    userStore.setAvatar(URL.createObjectURL(file))
  }
}

const saveUser = async () => {
  if (!canSave.value || isSaving.value) return
  isSaving.value = true
  try {
    if (isPortal.value) {
      const formData = new FormData()
      formData.append('first_name', firstName.value)
      formData.append('last_name', lastName.value)
      if (pendingFile.value) {
        formData.append('files', pendingFile.value, 'avatar.png')
      }
      const response = await api.updatePortalAccount(formData)
      portalStore.setUser(response?.data?.data?.user || portalStore.user)
    } else {
      const formData = new FormData()
      formData.append('files', pendingFile.value, 'avatar.png')
      await api.updateCurrentUser(formData)
    }
    pendingFile.value = null
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isSaving.value = false
  }
}

const removeAvatar = async () => {
  if (isSaving.value) return
  // Contacts cannot clear an avatar yet; they can replace it.
  if (isPortal.value) return
  try {
    await api.deleteUserAvatar()
    pendingFile.value = null
    userStore.clearAvatar()
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('account.avatarRemoved')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
}
</script>
