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
          <div v-for="field in nameFields" :key="field.name" class="space-y-2">
            <Label :for="`portal-${field.name}`">{{ field.label }}</Label>
            <Input
              :id="`portal-${field.name}`"
              :model-value="field.name === 'first_name' ? firstName : lastName"
              :autocomplete="field.autocomplete"
              @update:model-value="setNameField(field.name, $event)"
            />
          </div>
          <div class="space-y-2 sm:col-span-2">
            <Label for="portal-email">{{ $t('globals.terms.email') }}</Label>
            <Input id="portal-email" :model-value="portalStore.email" disabled />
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
        <div class="space-y-2">
          <Label for="account-email">{{ $t('globals.terms.email') }}</Label>
          <Input id="account-email" :model-value="userStore.email" disabled />
        </div>
      </template>

      <div class="space-y-3 border-t border-border pt-5">
        <div v-if="!isPortal" class="space-y-2">
          <Label for="account-current-password">{{ $t('account.currentPassword') }}</Label>
          <Input
            id="account-current-password"
            v-model="currentPassword"
            type="password"
            autocomplete="current-password"
            :placeholder="$t('account.currentPassword')"
          />
          <p class="text-xs text-muted-foreground">{{ $t('account.currentPasswordHint') }}</p>
        </div>
        <div class="space-y-1">
          <h2 class="text-base font-semibold text-foreground">
            {{ $t('portal.account.emailTitle') }}
          </h2>
          <p class="text-xs text-muted-foreground">{{ $t('portal.account.emailHelp') }}</p>
        </div>
        <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
          <Input
            id="portal-new-email"
            v-model.trim="newEmail"
            type="email"
            autocomplete="email"
            :placeholder="$t('portal.account.newEmail')"
          />
          <Button
            type="button"
            variant="outline"
            :disabled="!newEmail || emailSending || emailSaving"
            @click="sendEmailCode"
          >
            {{ emailSending ? $t('globals.messages.sending') : $t('portal.account.sendEmailCode') }}
          </Button>
        </div>
        <div v-if="emailCodeSent" class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
          <Input
            id="portal-email-code"
            v-model.trim="emailCode"
            inputmode="numeric"
            maxlength="6"
            autocomplete="one-time-code"
            :placeholder="$t('portal.account.emailCode')"
          />
          <Button
            type="button"
            :disabled="!emailCode || emailSaving"
            @click="changeEmail"
          >
            {{ emailSaving ? $t('globals.messages.saving') : $t('portal.account.changeEmail') }}
          </Button>
        </div>
      </div>

      <div class="space-y-3 border-t border-border pt-5">
        <div class="space-y-1">
          <h2 class="text-base font-semibold text-foreground">
            {{ $t('portal.account.passwordTitle') }}
          </h2>
          <p class="text-xs text-muted-foreground">{{ $t('portal.account.passwordHelp') }}</p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <Input
            id="portal-new-password"
            v-model="newPassword"
            type="password"
            autocomplete="new-password"
            :placeholder="$t('portal.account.newPassword')"
          />
          <Input
            id="portal-password-confirmation"
            v-model="passwordConfirmation"
            type="password"
            autocomplete="new-password"
            :placeholder="$t('portal.account.confirmPassword')"
          />
        </div>
        <Button
          type="button"
          :disabled="!newPassword || !passwordConfirmation || passwordSaving"
          @click="setPassword"
        >
          {{ passwordSaving ? $t('globals.messages.saving') : $t('portal.account.setPassword') }}
        </Button>
      </div>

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
import { isSurnameFirst } from '@shared-ui/utils/string'

const emitter = useEmitter()
const { t, locale } = useI18n()
const isSaving = ref(false)
const userStore = useUserStore()
const portalStore = usePortalStore()
const pendingFile = ref(null)
const newEmail = ref('')
const emailCode = ref('')
const emailCodeSent = ref(false)
const emailSending = ref(false)
const emailSaving = ref(false)
const currentPassword = ref('')
const newPassword = ref('')
const passwordConfirmation = ref('')
const passwordSaving = ref(false)

const isPortal = computed(() => portalStore.isContact)
const firstName = ref(portalStore.user?.first_name || '')
const lastName = ref(portalStore.user?.last_name || '')
const surnameFirst = computed(() => isSurnameFirst(
  portalStore.user?.first_name || '',
  portalStore.user?.last_name || ''
))
const nameFields = computed(() => {
  const fields = [
    { name: 'first_name', label: t('globals.terms.firstName'), autocomplete: 'given-name' },
    { name: 'last_name', label: t('globals.terms.lastName'), autocomplete: 'family-name' }
  ]
  return String(locale.value).startsWith('zh') ? fields.reverse() : fields
})
const setNameField = (name, value) => {
  const next = String(value ?? '').trim()
  if (name === 'first_name') firstName.value = next
  else lastName.value = next
}
const initials = computed(() => {
  const name = (surnameFirst.value
    ? [lastName.value, firstName.value]
    : [firstName.value, lastName.value]
  ).filter(Boolean).join(' ')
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

const showAccountError = (error) => {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
    variant: 'destructive',
    description: handleHTTPError(error).message
  })
}

const sendEmailCode = async () => {
  if (!newEmail.value || emailSending.value) return
  emailSending.value = true
  try {
    if (isPortal.value) {
      await api.sendPortalEmailCode({ email: newEmail.value })
    } else {
      await api.sendAgentEmailCode({ email: newEmail.value })
    }
    emailCodeSent.value = true
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('portal.codeSentTo', { email: newEmail.value })
    })
  } catch (error) {
    showAccountError(error)
  } finally {
    emailSending.value = false
  }
}

const changeEmail = async () => {
  if (!emailCode.value || emailSaving.value) return
  emailSaving.value = true
  try {
    if (isPortal.value) {
      const response = await api.changePortalEmail({
        email: newEmail.value,
        code: emailCode.value
      })
      portalStore.setUser(response?.data?.data?.user || portalStore.user)
    } else {
      const response = await api.changeAgentEmail({
        email: newEmail.value,
        code: emailCode.value,
        current_password: currentPassword.value
      })
      userStore.setCurrentUser(response?.data?.data)
    }
    currentPassword.value = ''
    newEmail.value = ''
    emailCode.value = ''
    emailCodeSent.value = false
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    showAccountError(error)
  } finally {
    emailSaving.value = false
  }
}

const setPassword = async () => {
  if (!newPassword.value || !passwordConfirmation.value || passwordSaving.value) return
  passwordSaving.value = true
  try {
    if (isPortal.value) {
      await api.setPortalPassword({
        password: newPassword.value,
        password_confirmation: passwordConfirmation.value
      })
    } else {
      await api.setAgentPassword({
        password: newPassword.value,
        password_confirmation: passwordConfirmation.value,
        current_password: currentPassword.value
      })
      currentPassword.value = ''
    }
    newPassword.value = ''
    passwordConfirmation.value = ''
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('portal.passwordSet')
    })
  } catch (error) {
    showAccountError(error)
  } finally {
    passwordSaving.value = false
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
