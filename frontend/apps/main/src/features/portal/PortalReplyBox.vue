<template>
  <form
    class="shrink-0 space-y-3 border-t border-border bg-background p-3"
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

    <div class="flex flex-wrap items-center gap-2">
      <input
        ref="fileInput"
        type="file"
        multiple
        class="min-w-0 flex-1 text-xs"
        :aria-label="t('globals.terms.attachment', 2)"
      />
      <Button type="submit" size="sm" :disabled="sending">
        <Spinner v-if="sending" class="size-4" />
        {{ sending ? t('globals.messages.sending') : t('globals.messages.send') }}
      </Button>
    </div>
  </form>
</template>

<script setup>
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Label } from '@shared-ui/components/ui/label'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { Textarea } from '@shared-ui/components/ui/textarea'

const props = defineProps({
  number: { type: String, required: true }
})

const emit = defineEmits(['sent'])

const { t } = useI18n()
const replyMessage = ref('')
const sending = ref(false)
const errorMessage = ref('')
const fileInput = ref(null)

const submit = async () => {
  const files = Array.from(fileInput.value?.files || [])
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
    emit('sent')
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    sending.value = false
  }
}
</script>
