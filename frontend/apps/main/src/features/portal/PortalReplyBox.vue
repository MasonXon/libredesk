<template>
  <div
    class="relative mx-3 mb-[9px] flex flex-col rounded-lg border border-border bg-surface px-2 pt-2 text-card-foreground transition-colors focus-within:border-primary focus-within:ring-[3px] focus-within:ring-primary-soft"
  >
    <Error v-if="errorMessage" :errorMessage="errorMessage" :border="true" class="mb-2" />

    <div class="flex-grow flex flex-col overflow-hidden">
      <ConversationEditor
        v-model:html-content="htmlContent"
        v-model:text-content="textContent"
        :placeholder="t('globals.terms.typeMessage')"
        :insert-content="insertContent"
        :auto-focus="false"
        :disabled="sending"
        :show-formatting="false"
        :enable-formatting="false"
        :enable-images="false"
        :text-block-separator="'\n'"
        :aria-label="t('globals.terms.reply')"
        :show-ai="false"
        :enable-typing-indicator="false"
        :enable-message-type-toggle="false"
        @send="submit"
        @files-dropped="addFiles"
      />
    </div>

    <ReplyBoxAttachmentPreview
      v-if="selectedFiles.length"
      :attachments="selectedFiles"
      :onDelete="handleFileDelete"
      class="mt-2"
    />

    <ReplyBoxMenuBar
      class="mt-2"
      :isSending="sending"
      :enableSend="canSend"
      :handleSend="submit"
      :handleFileUpload="handleFileUpload"
      :showGenerateReply="false"
      :showMacro="false"
      :showSendMenu="false"
      :canTogglePrivate="false"
      @emojiSelect="handleEmojiSelect"
    />
  </div>
</template>

<script setup>
import { ref, computed, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { trimTextEdges } from '@shared-ui/utils/messageTrim.js'
import { Error } from '@shared-ui/components/ui/error'
import ConversationEditor from '@main/components/editor/ConversationEditor.vue'
import ReplyBoxAttachmentPreview from '@main/features/conversation/message/attachment/ReplyBoxAttachmentPreview.vue'
import ReplyBoxMenuBar from '@main/features/conversation/ReplyBoxMenuBar.vue'

const props = defineProps({
  number: { type: String, required: true }
})

const emit = defineEmits(['sent'])

const { t } = useI18n()
const htmlContent = ref('')
const textContent = ref('')
const sending = ref(false)
const errorMessage = ref('')
const selectedFiles = ref([])
const insertContent = ref(null)

const canSend = computed(
  () =>
    !sending.value &&
    (textContent.value.trim().length > 0 || selectedFiles.value.length > 0)
)

const fileKey = (file) => `${file.name}-${file.size}-${file.lastModified}`

const newFileUUID = () =>
  typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(36).slice(2)}`

const addFiles = (files) => {
  const knownKeys = new Set(
    selectedFiles.value.map(
      (selected) =>
        `${selected.filename}-${selected.size}-${selected.file.lastModified}`
    )
  )
  const added = []
  for (const file of Array.from(files)) {
    const key = fileKey(file)
    if (knownKeys.has(key)) continue
    knownKeys.add(key)
    added.push({
      uuid: newFileUUID(),
      filename: file.name,
      size: file.size,
      file
    })
  }
  if (added.length) selectedFiles.value = [...selectedFiles.value, ...added]
}

const handleFileUpload = (event) => {
  addFiles(event.target.files)
}

const handleFileDelete = (uuid) => {
  selectedFiles.value = selectedFiles.value.filter((file) => file.uuid !== uuid)
}

const handleEmojiSelect = (emoji) => {
  insertContent.value = undefined
  nextTick(() => (insertContent.value = emoji))
}

const submit = async () => {
  if (sending.value) return
  const message = trimTextEdges(textContent.value)
  if (!message && selectedFiles.value.length === 0) {
    errorMessage.value = t('portal.emptyMessage')
    return
  }

  errorMessage.value = ''
  sending.value = true
  try {
    const body = new FormData()
    body.append('message', message)
    selectedFiles.value.forEach((file) => body.append('files', file.file))
    await api.replyPortalTicket(props.number, body)
    textContent.value = ''
    htmlContent.value = ''
    selectedFiles.value = []
    emit('sent')
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    sending.value = false
  }
}
</script>
