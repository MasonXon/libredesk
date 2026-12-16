<template>
  <Dialog :open="open" @update:open="$emit('update:open', $event)">
    <DialogContent>
      <DialogHeader>
        <DialogTitle>{{ t('ssoAccess.approveTitle') }}</DialogTitle>
        <DialogDescription>{{ request.email }}</DialogDescription>
      </DialogHeader>

      <div class="space-y-5">
        <div class="grid gap-3 rounded-lg border border-border p-3 text-sm sm:grid-cols-2">
          <div class="space-y-1">
            <p class="text-xs text-muted-foreground">{{ t('ssoAccess.source') }}</p>
            <p>{{ sourceLabel }}</p>
          </div>
          <div class="space-y-1">
            <p class="text-xs text-muted-foreground">{{ t('globals.terms.email') }}</p>
            <p class="break-all">{{ request.email }}</p>
            <p class="text-xs text-muted-foreground">{{ emailStatusLabel }}</p>
          </div>
        </div>

        <div class="space-y-2">
          <Label>{{ t('ssoAccess.role') }}</Label>
          <RadioGroup v-model="selectedRole" class="grid gap-2">
            <div class="flex items-start gap-3 rounded-lg border border-border p-3">
              <RadioGroupItem id="sso-access-role-agent" value="agent" class="mt-0.5" />
              <div class="min-w-0">
                <Label for="sso-access-role-agent">{{ t('ssoAccess.roleAgent') }}</Label>
                <p class="mt-1 text-xs text-muted-foreground">
                  {{ t('ssoAccess.roleAgentDescription') }}
                </p>
              </div>
            </div>
            <div class="flex items-start gap-3 rounded-lg border border-border p-3">
              <RadioGroupItem
                id="sso-access-role-contact"
                value="contact"
                class="mt-0.5"
                :disabled="!contactAvailable"
              />
              <div class="min-w-0">
                <Label for="sso-access-role-contact">{{ t('ssoAccess.roleContact') }}</Label>
                <p class="mt-1 text-xs text-muted-foreground">
                  {{ t('ssoAccess.roleContactDescription') }}
                </p>
                <p v-if="contactDisabledReason" class="mt-1 text-xs text-muted-foreground">
                  {{ contactDisabledReason }}
                </p>
              </div>
            </div>
          </RadioGroup>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div class="space-y-2">
            <Label for="sso-access-first-name">{{ t('ssoAccess.firstName') }}</Label>
            <Input id="sso-access-first-name" v-model="firstName" type="text" />
          </div>
          <div class="space-y-2">
            <Label for="sso-access-last-name">{{ t('ssoAccess.lastName') }}</Label>
            <Input id="sso-access-last-name" v-model="lastName" type="text" />
          </div>
        </div>
      </div>

      <DialogFooter>
        <Button type="button" variant="outline" :disabled="isLoading" @click="$emit('update:open', false)">
          {{ t('globals.messages.cancel') }}
        </Button>
        <Button type="button" :isLoading="isLoading" @click="approve">
          {{ t('ssoAccess.approve') }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@shared-ui/components/ui/dialog/index.js'
import { Input } from '@shared-ui/components/ui/input/index.js'
import { Label } from '@shared-ui/components/ui/label/index.js'
import { RadioGroup, RadioGroupItem } from '@shared-ui/components/ui/radio-group/index.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useAppSettingsStore } from '@main/stores/appSettings'
import { useUserStore } from '@main/stores/user'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import api from '@main/api'

const props = defineProps({
  open: {
    type: Boolean,
    required: true
  },
  request: {
    type: Object,
    required: true
  }
})

const emit = defineEmits(['update:open', 'reviewed'])

const { t } = useI18n()
const appSettingsStore = useAppSettingsStore()
const userStore = useUserStore()
const emitter = useEmitter()
const selectedRole = ref('agent')
const firstName = ref('')
const lastName = ref('')
const isLoading = ref(false)

const portalEnabled = computed(
  () => appSettingsStore.public_config?.['app.customer_portal_enabled'] === true
)
const canCreateContacts = computed(() => userStore.can('contacts:write'))
const contactAvailable = computed(() => portalEnabled.value && canCreateContacts.value)
const sourceLabel = computed(() =>
  t(props.request.source === 'portal' ? 'ssoAccess.sourcePortal' : 'ssoAccess.sourceAgent')
)
const emailStatusLabel = computed(() =>
  t(props.request.email_verified ? 'ssoAccess.emailVerified' : 'ssoAccess.emailUnverified')
)
const contactDisabledReason = computed(() => {
  if (portalEnabled.value && canCreateContacts.value) return ''
  if (!portalEnabled.value) return t('ssoAccess.roleContactDisabledPortal')
  return t('ssoAccess.roleContactDisabledPermission')
})

watch(
  [() => props.open, () => props.request],
  ([open, request]) => {
    if (!open) return
    const preferredRole = request.source === 'portal' ? 'contact' : 'agent'
    selectedRole.value = preferredRole === 'contact' && !contactAvailable.value ? 'agent' : preferredRole
    firstName.value = request.first_name || ''
    lastName.value = request.last_name || ''
  },
  { immediate: true }
)

watch(contactAvailable, (available) => {
  if (!available && selectedRole.value === 'contact') selectedRole.value = 'agent'
})

const approve = async () => {
  if (selectedRole.value === 'contact' && !contactAvailable.value) return

  try {
    isLoading.value = true
    const data = {
      first_name: firstName.value.trim(),
      last_name: lastName.value.trim()
    }
    if (selectedRole.value === 'contact') {
      await api.approveSSOAccessRequestContact(props.request.id, data)
    } else {
      await api.approveSSOAccessRequestAgent(props.request.id, data)
    }
    emit('update:open', false)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('ssoAccess.approved')
    })
    emit('reviewed')
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
}
</script>
