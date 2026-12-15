<template>
  <div class="h-full min-h-0 overflow-y-auto rounded-xl border border-border bg-card p-4">
    <section class="space-y-4">
      <Error v-if="errorMessage" :errorMessage="errorMessage" :border="true" />

      <div v-if="loading" class="flex justify-center py-10">
        <Spinner />
      </div>

      <div
        v-else-if="!canCreate"
        class="rounded-lg border border-border bg-card p-8 text-center text-sm text-muted-foreground"
      >
        {{
          label(
            'portal.newTicketUnavailable',
            'New tickets are not available right now. Reply to an existing ticket instead.'
          )
        }}
      </div>

      <form
        v-else
        class="space-y-4 rounded-lg border border-border bg-card p-4"
        @submit.prevent="submit"
      >
        <div v-if="form?.ask_subject" class="space-y-2">
          <Label for="subject">{{ label('globals.terms.subject', 'Subject') }}</Label>
          <Input id="subject" v-model.trim="subject" required />
        </div>

        <div v-for="field in form?.fields || []" :key="field.key" class="space-y-2">
          <Label :for="`field-${field.key}`">
            {{ field.label }}
            <span v-if="field.required" class="text-destructive">*</span>
          </Label>

          <Textarea
            v-if="field.type === 'textarea'"
            :id="`field-${field.key}`"
            v-model="values[field.key]"
            rows="3"
            :placeholder="field.placeholder"
            :required="field.required"
          />

          <select
            v-else-if="field.type === 'select'"
            :id="`field-${field.key}`"
            v-model="values[field.key]"
            class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
            :required="field.required"
          >
            <option value="">—</option>
            <option v-for="option in field.options || []" :key="option" :value="option">
              {{ option }}
            </option>
          </select>

          <label
            v-else-if="field.type === 'checkbox'"
            class="flex items-center gap-2 text-sm text-ink"
          >
            <input :id="`field-${field.key}`" v-model="values[field.key]" type="checkbox" />
            {{ field.placeholder || field.label }}
          </label>

          <Input
            v-else
            :id="`field-${field.key}`"
            v-model="values[field.key]"
            :type="field.type === 'link' ? 'url' : field.type"
            :placeholder="field.placeholder"
            :required="field.required"
          />
        </div>

        <div class="space-y-2">
          <Label for="message">{{ label('globals.terms.message', 'Message') }}</Label>
          <Textarea id="message" v-model="message" rows="6" required />
        </div>

        <div class="space-y-2">
          <Label for="files">{{ label('globals.terms.attachment', 'Attachments') }}</Label>
          <input id="files" ref="fileInput" type="file" multiple class="text-sm" />
        </div>

        <div class="flex justify-end">
          <Button type="submit" :disabled="sending">
            <Spinner v-if="sending" class="mr-2 h-4 w-4" />
            {{
              sending
                ? label('globals.messages.sending', 'Sending...')
                : label('portal.createTicket', 'Create ticket')
            }}
          </Button>
        </div>
      </form>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { Textarea } from '@shared-ui/components/ui/textarea'
import { usePortalStore } from '@main/stores/portal'
import { usePortalTicketsStore } from '@main/stores/portalTickets'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const label = (key, fallback) => {
  const translated = t(key, 1)
  return translated && translated !== key ? translated : fallback
}
const portal = usePortalStore()
const portalTickets = usePortalTicketsStore()

const form = ref(null)
const subject = ref('')
const message = ref('')
const values = ref({})
const loading = ref(true)
const sending = ref(false)
const errorMessage = ref('')
const fileInput = ref(null)

const canCreate = computed(
  () => Boolean(portal.config) && (portal.config.can_create || Boolean(route.query.article))
)

const load = async () => {
  loading.value = true
  errorMessage.value = ''
  try {
    const config = await portal.fetchConfig(true)
    if (config?.form_id > 0) {
      const response = await api.getPortalTicketForm(config.form_id)
      form.value = response?.data?.data || null
    }
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    loading.value = false
  }
}

const submit = async () => {
  errorMessage.value = ''
  sending.value = true
  try {
    const body = new FormData()
    body.append('subject', subject.value)
    body.append('message', message.value)
    if (route.query.article) body.append('article', route.query.article)
    if (route.query.article_locale) body.append('article_locale', route.query.article_locale)
    for (const field of form.value?.fields || []) {
      const value = values.value[field.key]
      if (field.type === 'checkbox') {
        if (value) body.append(`field_${field.key}`, 'yes')
      } else if (value !== undefined && value !== '') {
        body.append(`field_${field.key}`, value)
      }
    }
    for (const file of Array.from(fileInput.value?.files || [])) {
      body.append('files', file)
    }
    const response = await api.createPortalTicket(body)
    const data = response?.data?.data || {}
    await portalTickets.refresh()
    await portalTickets.fetchCount(true)
    router.push(data.redirect_to || { name: 'portal-tickets' })
  } catch (error) {
    errorMessage.value = handleHTTPError(error).message
  } finally {
    sending.value = false
  }
}

onMounted(load)
</script>
