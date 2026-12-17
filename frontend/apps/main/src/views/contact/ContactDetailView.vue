<template>
  <div class="flex h-full min-h-0 flex-col">
    <div v-if="contact" class="flex shrink-0 items-start gap-3 border-b border-border px-4 py-3">
      <AvatarUpload
        compact
        @upload="onUpload"
        @remove="onRemove"
        :src="contact.avatar_url || ''"
        :initials="contact ? formatPersonInitials(contact) : ''"
        :label="t('globals.messages.upload')"
      />

      <div class="min-w-0 flex-1 pt-0.5">
        <div class="flex min-w-0 items-center gap-2">
          <h2 class="truncate text-[15px] font-semibold text-ink">
            {{ formatPersonName(contact) }}
          </h2>
          <span
            v-if="contact.type"
            class="shrink-0 rounded-full border border-border bg-surface-2 px-1.5 py-0.5 text-[10px] font-semibold text-muted-foreground"
          >
            {{
              contact.type === 'visitor'
                ? $t('contact.type.visitor')
                : $t('contact.type.contact')
            }}
          </span>
          <span
            v-if="contact.type !== 'visitor'"
            :title="
              contact.totp_enabled
                ? t('account.twoFactorEnabledHelp')
                : t('account.twoFactorDisabledHelp')
            "
            class="shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-semibold"
            :class="
              contact.totp_enabled
                ? 'border-success/30 bg-success/10 text-success'
                : 'border-border bg-surface-2 text-muted-foreground'
            "
          >
            {{ t('globals.terms.twoFactor') }}
            {{ t(contact.totp_enabled ? 'globals.terms.enabled' : 'globals.terms.notEnabled') }}
          </span>
          <span
            v-if="!contact.enabled"
            class="flex shrink-0 items-center gap-1 rounded-full border border-destructive/30 bg-destructive/10 px-1.5 py-0.5 text-[10px] font-semibold text-destructive"
          >
            <ShieldOffIcon size="10" />
            {{ t('globals.terms.blocked') }}
          </span>
        </div>
        <p v-if="subtitle" class="mt-0.5 truncate text-xs text-muted-foreground">
          {{ subtitle }}
        </p>
      </div>

      <DropdownMenu v-if="canOpenActionsMenu">
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon" class="size-8 shrink-0">
            <MoreVerticalIcon class="size-4" />
            <span class="sr-only">{{ t('globals.terms.openMenu') }}</span>
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" class="w-[200px]">
          <DropdownMenuItem
            v-if="userStore.can('contacts:block')"
            class="cursor-pointer"
            @click="showBlockConfirmation = true"
          >
            <ShieldOffIcon v-if="contact.enabled" class="mr-2" size="15" />
            <ShieldCheckIcon v-else class="mr-2" size="15" />
            {{ t(contact.enabled ? 'globals.messages.block' : 'globals.messages.unblock') }}
          </DropdownMenuItem>
          <DropdownMenuItem
            v-if="userStore.can('contacts:export')"
            class="cursor-pointer"
            @click="exportContact"
          >
            <DownloadIcon class="mr-2" size="15" />
            {{ t('globals.messages.exportData') }}
          </DropdownMenuItem>
          <template v-if="userStore.can('contacts:delete')">
            <DropdownMenuSeparator />
            <DropdownMenuItem
              class="text-destructive cursor-pointer"
              @click="showDeleteConfirmation = true"
            >
              <Trash2Icon class="mr-2" size="15" />
              {{ t('contact.deleteContact') }}
            </DropdownMenuItem>
          </template>
        </DropdownMenuContent>
      </DropdownMenu>

      <Button
        variant="ghost"
        size="icon"
        class="size-8 shrink-0"
        :aria-label="t('globals.messages.close')"
        @click="closeDetail"
      >
        <X class="size-4" />
      </Button>
    </div>

    <div v-if="contact" class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4">
      <div class="space-y-6" :class="{ 'loading-fade': formLoading }">
        <div
          v-if="externalUserId || identities.length || contact.created_at"
          class="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted-foreground"
        >
          <span v-if="externalUserId" class="flex min-w-0 items-center gap-1.5">
            <IdCardIcon size="13" class="shrink-0" />
            <span class="truncate">{{ externalUserId }}</span>
          </span>
          <span
            v-for="identity in identities"
            :key="identity.channel + identity.identifier"
            class="flex items-center gap-1.5"
          >
            <WhatsAppIcon v-if="identity.channel === 'whatsapp'" class="size-3.5 shrink-0" />
            <IdCardIcon v-else size="13" class="shrink-0" />
            {{ identity.channel === 'whatsapp' ? '+' + identity.identifier : identity.identifier }}
          </span>
          <span class="flex items-center gap-1.5">
            <CalendarIcon size="13" class="shrink-0" />
            {{ $t('globals.terms.createdOn') }}
            {{ contact.created_at ? format(new Date(contact.created_at), 'PPP') : 'N/A' }}
          </span>
        </div>

        <section>
          <h3 class="text-[13px] font-semibold text-ink">
            {{ $t('contact.details') }}
          </h3>
          <ContactForm
            ref="contactFormRef"
            class="mt-4"
            :formLoading="formLoading"
            :onSubmit="onSubmit"
            :showActions="false"
          />
        </section>

        <section v-if="userStore.can('contact_notes:read')" class="space-y-3">
          <div class="flex items-center justify-between gap-3">
            <h3 class="text-[13px] font-semibold text-ink">
              {{ $t('globals.terms.note', 2) }}
            </h3>
            <Button
              v-if="userStore.can('contact_notes:write')"
              type="button"
              variant="ghost"
              size="sm"
              class="h-7 gap-1 rounded-full bg-primary-soft px-2.5 text-xs font-semibold text-primary-hover can-hover:hover:bg-primary-soft can-hover:hover:text-primary-hover"
              @click="notesRef?.startAddingNote()"
            >
              <PlusIcon size="14" />
              {{ $t('contact.addNote') }}
            </Button>
          </div>
          <ContactNotes ref="notesRef" compact :contactId="contact.id" />
        </section>
      </div>
    </div>

    <div v-else class="flex min-h-0 flex-1 items-center justify-center">
      <Spinner :absolute="false" />
    </div>

    <div
      v-if="contact && userStore.can('contacts:write')"
      class="flex shrink-0 items-center justify-end border-t border-border px-4 py-2.5"
    >
      <Button
        type="button"
        :isLoading="formLoading"
        :disabled="formLoading"
        @click="contactFormRef?.submit()"
      >
        {{ $t('globals.messages.save') }}
      </Button>
    </div>

    <AlertDialog :open="showBlockConfirmation" @update:open="(v) => (showBlockConfirmation = v)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {{ contact?.enabled ? t('contact.blockContact') : t('contact.unblockContact') }}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {{ contact?.enabled ? t('contact.blockConfirm') : t('contact.unblockConfirm') }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ t('globals.messages.cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            :variant="contact?.enabled ? 'destructive' : 'default'"
            @click="confirmToggleBlock"
          >
            {{ contact?.enabled ? t('globals.messages.block') : t('globals.messages.unblock') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <AlertDialog
      :open="showDeleteConfirmation"
      @update:open="(v) => (showDeleteConfirmation = v)"
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ t('contact.deleteContact') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ t('contact.deleteConfirm') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ t('globals.messages.cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" @click="confirmDelete">
            {{ t('globals.messages.delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { format } from 'date-fns'
import { useI18n } from 'vue-i18n'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { AvatarUpload } from '@shared-ui/components/ui/avatar'
import { Button } from '@shared-ui/components/ui/button'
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
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator
} from '@shared-ui/components/ui/dropdown-menu'
import { useUserStore } from '@/stores/user'
import { useContactStore } from '@/stores/contact'
import {
  ShieldOffIcon,
  ShieldCheckIcon,
  IdCardIcon,
  CalendarIcon,
  DownloadIcon,
  Trash2Icon,
  MoreVerticalIcon,
  PlusIcon,
  X
} from 'lucide-vue-next'
import api from '@/api'
import ContactForm from '@/features/contact/ContactForm.vue'
import ContactNotes from '@/features/contact/ContactNotes.vue'
import WhatsAppIcon from '@/components/icons/WhatsAppIcon.vue'
import { createFormSchema } from '@/features/contact/formSchema.js'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS, CONTACT_ACTIONS } from '@/constants/emitterEvents'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { formatPersonName, formatPersonInitials } from '@shared-ui/utils/string'
import { downloadBlobResponse, parseBlobError } from '@shared-ui/utils/file'
import { Spinner } from '@shared-ui/components/ui/spinner'

const { t } = useI18n()
const emitter = useEmitter()
const route = useRoute()
const router = useRouter()
const formLoading = ref(false)
const contact = ref(null)
const showBlockConfirmation = ref(false)
const showDeleteConfirmation = ref(false)
const notesRef = ref(null)
const contactFormRef = ref(null)
const userStore = useUserStore()
const contactStore = useContactStore()

const form = useForm({
  validationSchema: toTypedSchema(createFormSchema(t))
})

const canOpenActionsMenu = computed(
  () =>
    userStore.can('contacts:block') ||
    userStore.can('contacts:export') ||
    userStore.can('contacts:delete')
)

const subtitle = computed(() => {
  if (!contact.value) return ''
  if (contact.value.email) return contact.value.email
  if (contact.value.phone_number) return contact.value.phone_number
  return ''
})

const externalUserId = computed(() => contact.value?.external_user_id || '')
const identities = computed(() => contact.value?.channel_identities || [])

const paletteActions = {
  [CONTACT_ACTIONS.TOGGLE_BLOCK]: () => (showBlockConfirmation.value = true),
  [CONTACT_ACTIONS.EXPORT]: () => exportContact(),
  [CONTACT_ACTIONS.DELETE]: () => (showDeleteConfirmation.value = true)
}
const onPaletteAction = (action) => paletteActions[action]?.()

onMounted(() => {
  emitter.on(EMITTER_EVENTS.CONTACT_ACTION, onPaletteAction)
})

onUnmounted(() => {
  emitter.off(EMITTER_EVENTS.CONTACT_ACTION, onPaletteAction)
  contactStore.clearCurrent()
})

watch(() => route.params.id, fetchContact, { immediate: true })

async function fetchContact() {
  formLoading.value = true
  try {
    const { data } = await api.getContact(route.params.id)
    contact.value = data.data
    contactStore.setCurrent(data.data)
    form.setValues(data.data, false)
  } catch (err) {
    showError(err)
  } finally {
    formLoading.value = false
  }
}


const closeDetail = () => {
  router.push({ name: 'contacts' })
}

async function confirmToggleBlock() {
  showBlockConfirmation.value = false
  await toggleBlock()
}

async function toggleBlock() {
  try {
    await api.blockContact(contact.value.id, {
      enabled: !contact.value.enabled
    })
    await fetchContact()
    emitToast(
      contact.value.enabled ? t('contact.unblockedSuccessfully') : t('contact.blockedSuccessfully')
    )
  } catch (err) {
    showError(err)
  }
}

async function confirmDelete() {
  showDeleteConfirmation.value = false
  try {
    formLoading.value = true
    const deletedId = contact.value.id
    await api.deleteContact(deletedId)
    emitter.emit(EMITTER_EVENTS.REFRESH_LIST, { model: 'contact', deletedId })
    emitToast(t('globals.messages.deletedSuccessfully'))
    closeDetail()
  } catch (err) {
    showError(err)
  } finally {
    formLoading.value = false
  }
}

async function exportContact() {
  try {
    const response = await api.exportContact(contact.value.id)
    downloadBlobResponse(response, `contact-${contact.value.id}-data.json`)
  } catch (err) {
    showError(await parseBlobError(err))
  }
}

const onSubmit = form.handleSubmit(async (values) => {
  try {
    formLoading.value = true
    await api.updateContact(contact.value.id, { ...values })
    await fetchContact()
    emitToast(t('globals.messages.savedSuccessfully'))
  } catch (err) {
    showError(err)
  } finally {
    formLoading.value = false
  }
})

async function onUpload(file) {
  try {
    formLoading.value = true
    const formData = new FormData()
    if (file) formData.append('files', file)
    else formData.append('remove_avatar', 'true')
    formData.append('first_name', form.values.first_name)
    formData.append('last_name', form.values.last_name)
    formData.append('email', form.values.email)
    formData.append('phone_number', form.values.phone_number)
    formData.append('phone_number_country_code', form.values.phone_number_country_code)
    formData.append('country', form.values.country || '')
    formData.append('company', form.values.company || '')
    formData.append('enabled', form.values.enabled)
    const { data } = await api.updateContact(contact.value.id, formData)
    contact.value.avatar_url = data.avatar_url
    form.setFieldValue('avatar_url', data.avatar_url)
    emitToast(t('toast.avatarUpdated'))
    fetchContact()
  } catch (err) {
    showError(err)
  } finally {
    formLoading.value = false
  }
}

async function onRemove() {
  contact.value.avatar_url = null
  form.setFieldValue('avatar_url', null)
  await onUpload(null)
}

function emitToast(description) {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, { description })
}

function showError(err) {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
    variant: 'destructive',
    description: handleHTTPError(err).message
  })
}
</script>
