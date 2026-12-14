<template>
  <section class="space-y-4">
    <div class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <router-link to="/portal" class="text-sm text-muted-foreground hover:text-foreground">
          ← {{ label('globals.terms.myTicket', 'My tickets') }}
        </router-link>
        <h1 class="mt-1 truncate text-xl font-semibold text-ink">
          {{ ticket?.subject }}
        </h1>
        <p class="text-xs text-muted-foreground">
          #{{ ticket?.reference_number }} · {{ formatDate(ticket?.created_at) }}
        </p>
      </div>
      <span
        v-if="ticket"
        :class="statusClass(ticket.status_class)"
        class="inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-xs font-medium"
      >
        {{ ticket.status_label }}
      </span>
    </div>

    <Error v-if="errorMessage" :errorMessage="errorMessage" :border="true" />

    <div v-if="loading" class="flex justify-center py-10">
      <Spinner />
    </div>

    <template v-else-if="ticket">
      <div v-if="ticket.page < ticket.total_pages" class="flex justify-center">
        <Button
          type="button"
          variant="outline"
          size="sm"
          :disabled="loadingEarlier"
          @click="loadEarlier"
        >
          <Spinner v-if="loadingEarlier" class="mr-2 h-4 w-4" />
          {{ label('portal.loadEarlierMessages', 'Load earlier messages') }}
        </Button>
      </div>

      <div class="space-y-3">
        <div
          v-for="message in ticket.messages"
          :key="message.id"
          class="rounded-lg border border-border bg-card p-4"
        >
          <div class="flex items-center justify-between gap-3">
            <span v-if="!message.group_with_prev" class="text-sm font-medium text-ink">
              {{ message.author_name }}
            </span>
            <span v-else class="text-sm text-muted-foreground">·</span>
            <span class="text-xs text-muted-foreground">{{ formatDate(message.created_at) }}</span>
          </div>

          <div
            v-if="message.html"
            class="prose prose-sm mt-2 max-w-none break-words text-ink"
            v-html="message.html"
          ></div>
          <p v-else class="mt-2 whitespace-pre-wrap break-words text-sm text-ink">
            {{ message.text }}
          </p>

          <div v-if="message.attachments?.length" class="mt-3 flex flex-wrap gap-2">
            <a
              v-for="file in message.attachments"
              :key="file.uuid"
              :href="file.url"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center gap-1 rounded-md border border-border px-2 py-1 text-xs text-muted-foreground hover:text-foreground"
            >
              {{ file.name }}
            </a>
          </div>
        </div>
      </div>

      <form class="space-y-3 rounded-lg border border-border bg-card p-4" @submit.prevent="submitReply">
        <Label for="reply-message">{{ label('globals.terms.reply', 'Reply') }}</Label>
        <Textarea
          id="reply-message"
          v-model="replyMessage"
          rows="4"
          :placeholder="label('globals.terms.typeMessage', 'Type your message...')"
        />
        <input ref="fileInput" type="file" multiple class="text-sm" />
        <div class="flex justify-end">
          <Button type="submit" :disabled="sending">
            <Spinner v-if="sending" class="mr-2 h-4 w-4" />
            {{ sending ? label('globals.messages.sending', 'Sending...') : label('globals.messages.send', 'Send') }}
          </Button>
        </div>
      </form>
    </template>
  </section>
</template>

<script setup>
import { onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Label } from '@shared-ui/components/ui/label'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { Textarea } from '@shared-ui/components/ui/textarea'

const route = useRoute()
const { t } = useI18n()
const label = (key, fallback) => {
  const translated = t(key, 1)
  return translated && translated !== key ? translated : fallback
}

const ticket = ref(null)
const loading = ref(true)
const loadingEarlier = ref(false)
const sending = ref(false)
const errorMessage = ref('')
const replyMessage = ref('')
const fileInput = ref(null)

const load = async () => {
  loading.value = true
  errorMessage.value = ''
  try {
    const response = await api.getPortalTicket(route.params.number)
    ticket.value = response?.data?.data || null
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    loading.value = false
  }
}

const loadEarlier = async () => {
  const nextPage = (ticket.value?.page || 1) + 1
  if (nextPage > (ticket.value?.total_pages || 1)) return
  loadingEarlier.value = true
  errorMessage.value = ''
  try {
    const response = await api.getPortalTicket(route.params.number, { page: nextPage })
    const data = response?.data?.data
    if (data?.messages?.length) {
      const seen = new Set((ticket.value.messages || []).map((message) => message.id))
      const earlier = data.messages.filter((message) => !seen.has(message.id))
      ticket.value.messages = [...earlier, ...(ticket.value.messages || [])]
    }
    ticket.value.page = data?.page || nextPage
    ticket.value.total_pages = data?.total_pages || ticket.value.total_pages
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    loadingEarlier.value = false
  }
}

const submitReply = async () => {
  const files = Array.from(fileInput.value?.files || [])
  if (!replyMessage.value.trim() && files.length === 0) {
    errorMessage.value = label('portal.emptyMessage', 'Write a message or attach a file first.')
    return
  }
  errorMessage.value = ''
  sending.value = true
  try {
    const body = new FormData()
    body.append('message', replyMessage.value)
    files.forEach((file) => body.append('files', file))
    await api.replyPortalTicket(route.params.number, body)
    replyMessage.value = ''
    if (fileInput.value) fileInput.value.value = ''
    await load()
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    sending.value = false
  }
}

const formatDate = (value) => {
  if (!value) return ''
  return new Date(value).toLocaleString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
  })
}

const statusClass = (status) => {
  if (status === 'resolved') return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
  if (status === 'waiting') return 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
  return 'bg-blue-50 text-blue-700 dark:bg-blue-950 dark:text-blue-300'
}

watch(() => route.params.number, load)
onMounted(load)
</script>
