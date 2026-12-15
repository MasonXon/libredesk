<template>
  <form
    class="relative shrink-0 space-y-3 border-t border-border bg-background p-3"
    @submit.prevent="submit"
  >
    <Error v-if="errorMessage" :errorMessage="errorMessage" :border="true" />

    <Label for="portal-reply-message" class="sr-only">
      {{ t('globals.terms.reply', 1) }}
    </Label>
    <Textarea
      id="portal-reply-message"
      v-model="replyMessage"
      rows="3"
      :placeholder="t('globals.terms.typeMessage')"
    />

    <div
      v-if="selectedFiles.length"
      class="space-y-1 rounded-md border border-border bg-surface-2 px-3 py-2 text-xs"
    >
      <p class="font-medium text-ink-soft">
        {{ t('globals.terms.attachment', selectedFiles.length) }} ({{ selectedFiles.length }})
      </p>
      <ul class="space-y-0.5 text-muted-foreground">
        <li
          v-for="(file, index) in selectedFiles"
          :key="`${file.name}-${index}`"
          class="truncate"
          :title="file.name"
        >
          {{ file.name }}
        </li>
      </ul>
    </div>

    <div class="relative flex flex-wrap items-center gap-2">
      <input
        ref="fileInput"
        type="file"
        multiple
        class="hidden"
        :aria-label="t('globals.terms.attachment', 2)"
        @change="handleFileChange"
      />

      <div class="flex items-center gap-1">
        <Tooltip>
          <TooltipTrigger as-child>
            <Toggle
              :class="ICON_BUTTON_CLASS"
              variant="outline"
              :aria-label="t('globals.messages.attachFile')"
              :pressed="false"
              @click="triggerFileUpload"
            >
              <Paperclip class="h-3.5 w-3.5" />
            </Toggle>
          </TooltipTrigger>
          <TooltipContent>{{ t('globals.messages.attachFile') }}</TooltipContent>
        </Tooltip>

        <Tooltip>
          <TooltipTrigger as-child>
            <Toggle
              ref="emojiTriggerRef"
              :class="ICON_BUTTON_CLASS"
              variant="outline"
              :aria-label="t('globals.messages.addEmoji')"
              :pressed="isEmojiPickerVisible"
              @click="toggleEmojiPicker"
            >
              <Smile class="h-3.5 w-3.5" />
            </Toggle>
          </TooltipTrigger>
          <TooltipContent>{{ t('globals.messages.addEmoji') }}</TooltipContent>
        </Tooltip>
      </div>

      <Button
        type="submit"
        class="ml-auto h-7 max-md:h-11 px-3 text-xs"
        :disabled="sending"
      >
        <Spinner v-if="sending" class="size-4" />
        {{ sending ? t('globals.messages.sending') : t('globals.messages.send') }}
      </Button>
    </div>

    <EmojiPicker
      v-if="isEmojiPickerVisible"
      ref="emojiPickerRef"
      :native="true"
      class="absolute bottom-16 left-3 z-20"
      @select="onSelectEmoji"
    />
  </form>
</template>

<script setup>
import { defineAsyncComponent, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import { Paperclip, Smile } from 'lucide-vue-next'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Label } from '@shared-ui/components/ui/label'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { Textarea } from '@shared-ui/components/ui/textarea'
import { Toggle } from '@shared-ui/components/ui/toggle'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'

const ICON_BUTTON_CLASS =
  'h-7 w-7 border-border/70 bg-background p-0 text-muted-foreground shadow-none max-md:min-h-11 max-md:min-w-11'

const EmojiPicker = defineAsyncComponent(async () => {
  const [mod] = await Promise.all([import('vue3-emoji-picker'), import('vue3-emoji-picker/css')])
  return mod.default || mod
})

const props = defineProps({
  number: { type: String, required: true }
})

const emit = defineEmits(['sent'])

const { t } = useI18n()
const replyMessage = ref('')
const sending = ref(false)
const errorMessage = ref('')
const fileInput = ref(null)
const selectedFiles = ref([])
const isEmojiPickerVisible = ref(false)
const emojiPickerRef = ref(null)
const emojiTriggerRef = ref(null)

onClickOutside(
  emojiPickerRef,
  () => {
    isEmojiPickerVisible.value = false
  },
  { ignore: [emojiTriggerRef] }
)

const triggerFileUpload = () => {
  fileInput.value.value = ''
  fileInput.value.click()
}

const handleFileChange = () => {
  const fileKey = (file) => `${file.name}-${file.size}-${file.lastModified}`
  const existingKeys = new Set(selectedFiles.value.map(fileKey))
  const newFiles = Array.from(fileInput.value.files).filter(
    (file) => !existingKeys.has(fileKey(file))
  )
  selectedFiles.value = [...selectedFiles.value, ...newFiles]
}

const toggleEmojiPicker = () => {
  isEmojiPickerVisible.value = !isEmojiPickerVisible.value
}

const onSelectEmoji = (emoji) => {
  replyMessage.value += emoji.i
}

const submit = async () => {
  const files = selectedFiles.value
  if (!replyMessage.value.trim() && files.length === 0) {
    errorMessage.value = t('portal.emptyMessage')
    return
  }

  errorMessage.value = ''
  sending.value = true
  try {
    const body = new FormData()
    body.append('message', replyMessage.value)
    files.forEach((file) => body.append('files', file))
    await api.replyPortalTicket(props.number, body)
    replyMessage.value = ''
    fileInput.value.value = ''
    selectedFiles.value = []
    emit('sent')
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    sending.value = false
  }
}
</script>
