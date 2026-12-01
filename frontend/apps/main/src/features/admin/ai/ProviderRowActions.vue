<template>
  <div class="flex justify-end">
    <DropdownMenu>
      <DataTableActionTrigger />
      <DropdownMenuContent align="end">
        <DropdownMenuItem @click="$emit('edit', provider)">
          <Pencil class="mr-2 h-4 w-4" />
          {{ $t('globals.messages.edit') }}
        </DropdownMenuItem>
        <DropdownMenuItem v-if="!provider.is_default" @click="makeDefault">
          <Star class="mr-2 h-4 w-4" />
          {{ $t('admin.ai.setDefault') }}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem class="text-destructive focus:text-destructive" @click="alertOpen = true">
          <Trash class="mr-2 h-4 w-4" />
          {{ $t('globals.messages.delete') }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </div>

  <AlertDialog :open="alertOpen" @update:open="alertOpen = $event">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ $t('globals.messages.areYouAbsolutelySure') }}</AlertDialogTitle>
        <AlertDialogDescription>
          {{ $t('admin.ai.deleteProviderConfirmation', { name: provider.name }) }}
        </AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ $t('globals.messages.cancel') }}</AlertDialogCancel>
        <AlertDialogAction variant="destructive" @click="remove">
          {{ $t('globals.messages.delete') }}
        </AlertDialogAction>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script setup>
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Pencil, Star, Trash } from 'lucide-vue-next'
import DataTableActionTrigger from '@main/components/datatable/DataTableActionTrigger.vue'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator
} from '@shared-ui/components/ui/dropdown-menu'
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
import api from '@/api'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const props = defineProps({
  provider: {
    type: Object,
    required: true
  }
})

defineEmits(['edit'])

const { t } = useI18n()
const emitter = useEmitter()
const alertOpen = ref(false)

const announce = (description, variant = 'success') => {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, { variant, description })
}

const onError = (error) => announce(handleHTTPError(error).message, 'destructive')

const makeDefault = async () => {
  try {
    await api.setDefaultAIProvider(props.provider.id)
    emitter.emit(EMITTER_EVENTS.REFRESH_LIST, { model: 'ai_providers' })
    announce(t('globals.messages.savedSuccessfully'))
  } catch (error) {
    onError(error)
  }
}

const remove = async () => {
  try {
    await api.deleteAIProvider(props.provider.id)
    alertOpen.value = false
    emitter.emit(EMITTER_EVENTS.REFRESH_LIST, { model: 'ai_providers' })
    announce(t('globals.messages.deletedSuccessfully'))
  } catch (error) {
    onError(error)
  }
}
</script>
