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
            :disabled="!emailCode || emailSaving || (totpEnabled && !emailTOTPCode)"
            @click="changeEmail"
          >
            {{ emailSaving ? $t('globals.messages.saving') : $t('portal.account.changeEmail') }}
          </Button>
        </div>
        <Input
          v-if="emailCodeSent && totpEnabled"
          id="portal-email-totp"
          v-model.trim="emailTOTPCode"
          inputmode="numeric"
          maxlength="11"
          autocomplete="one-time-code"
          :placeholder="$t('account.twoFactorCode')"
        />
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
          <Input
            v-if="totpEnabled"
            id="portal-password-totp"
            v-model.trim="passwordTOTPCode"
            inputmode="numeric"
            maxlength="11"
            autocomplete="one-time-code"
            class="sm:col-span-2"
            :placeholder="$t('account.twoFactorCode')"
          />
        </div>
        <Button
          type="button"
          :disabled="!newPassword || !passwordConfirmation || passwordSaving || (totpEnabled && !passwordTOTPCode)"
          @click="setPassword"
        >
          {{ passwordSaving ? $t('globals.messages.saving') : $t('portal.account.setPassword') }}
        </Button>
      </div>

      <div class="space-y-3 border-t border-border pt-5">
        <div v-if="setup2fa && !totpEnabled" class="space-y-1">
          <h2 class="text-base font-semibold text-foreground">
            {{ $t('account.twoFactorSetupRequired') }}
          </h2>
          <p class="text-xs text-muted-foreground">{{ $t('account.twoFactorSetupRequiredHelp') }}</p>
        </div>
        <div class="space-y-1">
          <h2 class="text-base font-semibold text-foreground">{{ $t('account.twoFactorTitle') }}</h2>
          <p class="text-xs text-muted-foreground">
            {{ totpEnabled ? $t('account.twoFactorEnabledHelp') : $t('account.twoFactorDisabledHelp') }}
          </p>
        </div>

        <template v-if="totpSetup">
          <img
            :src="totpSetup.qr_code"
            alt=""
            class="h-64 w-64 rounded-lg border border-border bg-white p-2 [image-rendering:pixelated]"
          />
          <div class="space-y-1">
            <p class="text-xs text-muted-foreground">{{ $t('account.twoFactorManualKey') }}</p>
            <code class="block rounded-md border border-border bg-muted px-3 py-2 text-xs">{{ totpSetup.secret }}</code>
          </div>
          <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
            <Input
              id="totp-enable-code"
              ref="totpEnableInputRef"
              v-model.trim="totpCode"
              inputmode="numeric"
              maxlength="6"
              autocomplete="one-time-code"
              :placeholder="$t('account.twoFactorCode')"
            />
            <Button type="button" :disabled="!totpCode || totpBusy" @click="enableTwoFactor">
              {{ $t('account.twoFactorEnable') }}
            </Button>
          </div>
          <div class="flex flex-wrap gap-2">
            <Button
              type="button"
              variant="ghost"
              :disabled="totpBusy"
              @click="startTwoFactorSetup({ reset: true })"
            >
              {{ $t('account.twoFactorResetSetup') }}
            </Button>
            <Button v-if="!setup2fa" type="button" variant="ghost" @click="cancelTOTPSetup">
              {{ $t('globals.messages.cancel') }}
            </Button>
          </div>
          <p class="text-xs text-muted-foreground">{{ $t('account.twoFactorResetSetupHelp') }}</p>
        </template>

        <template v-else-if="recoveryCodes.length">
          <p class="text-xs text-muted-foreground">{{ $t('account.twoFactorRecoveryHelp') }}</p>
          <div class="relative">
            <ul class="grid gap-0.5 rounded-md border border-border bg-muted px-3 py-2 pr-9 font-mono text-xs leading-tight">
              <li v-for="code in recoveryCodes" :key="code">{{ code }}</li>
            </ul>
            <CopyButton :text="recoveryCodes.join('\n')" class="absolute right-1 top-1" />
          </div>
          <div class="flex flex-wrap gap-2">
            <Button type="button" variant="outline" @click="downloadRecoveryCodes">
              {{ $t('account.twoFactorDownloadRecovery') }}
            </Button>
            <Button type="button" variant="outline" @click="finishRecoveryCodes">
              {{ $t('account.twoFactorRecoverySaved') }}
            </Button>
          </div>
        </template>

        <template v-else-if="totpEnabled">
          <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
            <Input
              id="totp-disable-code"
              v-model.trim="totpDisableCode"
              inputmode="numeric"
              maxlength="11"
              autocomplete="one-time-code"
              :placeholder="$t('account.twoFactorCode')"
            />
            <Button
              type="button"
              variant="destructive"
              :disabled="!totpDisableCode || totpBusy"
              @click="disableTwoFactor"
            >
              {{ $t('account.twoFactorDisable') }}
            </Button>
          </div>
        </template>

        <Button
          v-else
          type="button"
          variant="outline"
          class="self-start"
          :disabled="totpBusy"
          @click="startTwoFactorSetup()"
        >
          {{ $t('account.twoFactorEnable') }}
        </Button>
      </div>

      <Button class="self-start" @click="saveUser" :isLoading="isSaving" :disabled="!canSave">
        {{ $t('globals.messages.saveChanges') }}
      </Button>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '../../../stores/user'
import { usePortalStore } from '../../../stores/portal'
import { Button } from '@shared-ui/components/ui/button'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import { AvatarUpload } from '@shared-ui/components/ui/avatar'
import CopyButton from '../../../components/button/CopyButton.vue'
import { useEmitter } from '../../../composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { EMITTER_EVENTS } from '../../../constants/emitterEvents.js'
import { useI18n } from 'vue-i18n'
import api from '../../../api'
import { isSurnameFirst } from '@shared-ui/utils/string'

const emitter = useEmitter()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const isSaving = ref(false)
const userStore = useUserStore()
const portalStore = usePortalStore()
const pendingFile = ref(null)
const newEmail = ref('')
const emailCode = ref('')
const emailCodeSent = ref(false)
const emailSending = ref(false)
const emailSaving = ref(false)
const newPassword = ref('')
const passwordConfirmation = ref('')
const passwordSaving = ref(false)
const emailTOTPCode = ref('')
const passwordTOTPCode = ref('')
const totpSetup = ref(null)
const totpCode = ref('')
const totpDisableCode = ref('')
const recoveryCodes = ref([])
const totpBusy = ref(false)
const totpEnableInputRef = ref(null)
// The setup card is fetched and inserted after mount, so autofocus alone never fires.
watch(totpSetup, async (value) => {
  if (!value) return
  await nextTick()
  totpEnableInputRef.value?.$el?.focus?.()
}, { flush: 'post' })

const isPortal = computed(() => route.path.startsWith('/portal') || portalStore.isContact)
const setup2fa = computed(() => route.query.setup2fa === '1')
const setupNext = computed(() => {
  const next = route.query.next
  if (typeof next === 'string' && next) return next
  return isPortal.value ? '/portal' : '/inboxes/assigned'
})
const totpEnabled = computed(() =>
  isPortal.value
    ? Boolean(portalStore.user?.totp_enabled)
    : Boolean(userStore.user?.totp_enabled)
)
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
        code: emailCode.value,
        totp_code: emailTOTPCode.value
      })
      portalStore.setUser(response?.data?.data?.user || portalStore.user)
    } else {
      const response = await api.changeAgentEmail({
        email: newEmail.value,
        code: emailCode.value,
        totp_code: emailTOTPCode.value
      })
      userStore.setCurrentUser(response?.data?.data)
    }
    newEmail.value = ''
    emailCode.value = ''
    emailTOTPCode.value = ''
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
        password_confirmation: passwordConfirmation.value,
        totp_code: passwordTOTPCode.value
      })
    } else {
      await api.setAgentPassword({
        password: newPassword.value,
        password_confirmation: passwordConfirmation.value,
        totp_code: passwordTOTPCode.value
      })
    }
    newPassword.value = ''
    passwordConfirmation.value = ''
    passwordTOTPCode.value = ''
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('portal.passwordSet')
    })
  } catch (error) {
    showAccountError(error)
  } finally {
    passwordSaving.value = false
  }
}

const setTOTPEnabled = (enabled) => {
  if (isPortal.value) {
    portalStore.setUser({ ...portalStore.user, totp_enabled: enabled })
  } else {
    userStore.setCurrentUser({ ...userStore.user, totp_enabled: enabled })
  }
}

const startTwoFactorSetup = async ({ reset = false } = {}) => {
  if (totpBusy.value || (!reset && totpSetup.value)) return
  totpBusy.value = true
  try {
    const response = isPortal.value
      ? await api.setupPortal2FA(reset ? { reset: true } : undefined)
      : await api.setupAgent2FA(reset ? { reset: true } : undefined)
    totpSetup.value = response?.data?.data || null
    totpCode.value = ''
  } catch (error) {
    showAccountError(error)
  } finally {
    totpBusy.value = false
  }
}

onMounted(() => {
  if (setup2fa.value && !totpEnabled.value) startTwoFactorSetup()
})

const cancelTOTPSetup = () => {
  totpSetup.value = null
  totpCode.value = ''
}

const enableTwoFactor = async () => {
  if (!totpCode.value || totpBusy.value) return
  totpBusy.value = true
  try {
    const response = isPortal.value
      ? await api.enablePortal2FA({ code: totpCode.value })
      : await api.enableAgent2FA({ code: totpCode.value })
    recoveryCodes.value = response?.data?.data?.recovery_codes || []
    totpSetup.value = null
    totpCode.value = ''
    setTOTPEnabled(true)
    portalStore.clearTwoFactorDeadline()
  } catch (error) {
    showAccountError(error)
  } finally {
    totpBusy.value = false
  }
}

const finishRecoveryCodes = async () => {
  recoveryCodes.value = []
  if (!setup2fa.value) return
  if (isPortal.value) {
    await portalStore.fetchSession(true)
  } else {
    await userStore.getCurrentUser()
    await portalStore.fetchSession(true).catch(() => {})
  }
  await router.push(setupNext.value)
}

const downloadRecoveryCodes = () => {
  if (!recoveryCodes.value.length) return
  const email = (isPortal.value ? portalStore.email : userStore.email) || ''
  const text = [
    t('account.twoFactorRecoveryFileHeader'),
    `${t('globals.terms.email')}: ${email}`,
    '',
    ...recoveryCodes.value
  ].join('\n')
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = 'two-factor-recovery-codes.txt'
  document.body.appendChild(link)
  link.click()
  link.remove()
  // Revoking in the same tick cancels the in-flight download in Firefox/Safari.
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

const disableTwoFactor = async () => {
  if (!totpDisableCode.value || totpBusy.value) return
  totpBusy.value = true
  try {
    if (isPortal.value) {
      await api.disablePortal2FA({ code: totpDisableCode.value })
    } else {
      await api.disableAgent2FA({ code: totpDisableCode.value })
    }
    totpDisableCode.value = ''
    setTOTPEnabled(false)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    showAccountError(error)
  } finally {
    totpBusy.value = false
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
