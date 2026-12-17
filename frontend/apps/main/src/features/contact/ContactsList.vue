<template>
  <div class="flex h-full min-h-0 flex-col">
    <div class="flex shrink-0 items-center gap-2 border-b border-border px-2.5 py-2">
      <SearchInput
        class="min-w-0 flex-1"
        input-class="h-8"
        v-model="searchTerm"
        :placeholder="$t('globals.messages.searchByNameEmailOrPhone')"
        :clear-label="$t('globals.messages.clearSearch')"
        @update:model-value="fetchContactsDebounced"
      />

      <Popover>
        <PopoverTrigger as-child>
          <Button
            type="button"
            variant="outline"
            size="icon"
            class="size-8 shrink-0"
            :aria-label="$t('globals.messages.sortBy')"
          >
            <ArrowDownWideNarrow size="16" class="text-muted-foreground" />
          </Button>
        </PopoverTrigger>
        <PopoverContent class="w-[200px] p-4 flex flex-col gap-4">
          <Select v-model="orderByField" @update:model-value="fetchContacts">
            <SelectTrigger class="h-8 w-full">
              <SelectValue :placeholder="orderByField" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem :value="'users.created_at'">{{
                $t('globals.terms.createdAt')
              }}</SelectItem>
              <SelectItem :value="'users.email'">{{ $t('globals.terms.email') }}</SelectItem>
            </SelectContent>
          </Select>

          <Select v-model="orderByDirection" @update:model-value="fetchContacts">
            <SelectTrigger class="h-8 w-full">
              <SelectValue :placeholder="orderByDirection" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem :value="'asc'">{{ $t('globals.terms.ascending') }}</SelectItem>
              <SelectItem :value="'desc'">{{ $t('globals.terms.descending') }}</SelectItem>
            </SelectContent>
          </Select>
        </PopoverContent>
      </Popover>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
      <template v-if="loading">
        <div
          v-for="i in 8"
          :key="i"
          class="flex items-center gap-2.5 border-b border-border px-3 py-2.5 last:border-b-0"
        >
          <Skeleton class="size-8 shrink-0 rounded-full" />
          <div class="min-w-0 flex-1 space-y-1.5">
            <Skeleton class="h-3 w-2/3" />
            <Skeleton class="h-3 w-1/2" />
          </div>
        </div>
      </template>

      <template v-else-if="contacts.length">
        <router-link
          v-for="contact in contacts"
          :key="contact.id"
          :to="{ name: 'contact-detail', params: { id: contact.id } }"
          class="flex items-center gap-2.5 border-b border-border px-3 py-2.5 transition-colors last:border-b-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          :class="
            contact.id === activeContactId
              ? 'bg-primary-soft'
              : 'can-hover:hover:bg-surface-2'
          "
        >
          <Avatar class="size-8 shrink-0 border">
            <AvatarImage :src="contact.avatar_url || ''" />
            <AvatarFallback class="text-[11px] font-medium">
              {{ formatPersonInitials(contact) }}
            </AvatarFallback>
          </Avatar>

          <div class="min-w-0 flex-1">
            <div class="flex min-w-0 items-center gap-1">
              <p class="truncate text-[13px] font-semibold text-ink">
                {{ formatPersonName(contact) }}
              </p>
              <Badge
                v-if="contact.type === 'visitor'"
                variant="secondary"
                class="shrink-0 px-1.5 py-0 text-[10px] font-medium"
              >
                {{ $t('contact.type.visitor') }}
              </Badge>
              <Badge
                v-else
                :variant="contact.totp_enabled ? 'success' : 'secondary'"
                class="shrink-0 px-1.5 py-0 text-[10px] font-medium"
                :title="
                  contact.totp_enabled
                    ? $t('account.twoFactorEnabledHelp')
                    : $t('account.twoFactorDisabledHelp')
                "
              >
                {{ $t('globals.terms.twoFactor') }} {{ contact.totp_enabled ? '✓' : '✕' }}
              </Badge>
              <Badge
                v-if="!contact.enabled"
                variant="destructive"
                class="shrink-0 px-1.5 py-0 text-[10px] font-medium"
              >
                {{ $t('globals.terms.blocked') }}
              </Badge>
            </div>
            <p class="truncate text-xs text-muted-foreground">{{ contact.email }}</p>
          </div>

          <ChevronRight class="size-4 shrink-0 text-muted-foreground/60" aria-hidden="true" />
        </router-link>
      </template>

      <div v-else class="flex h-full min-h-40 flex-col items-center justify-center gap-1 px-6 text-center">
        <p class="text-sm text-muted-foreground">{{ $t('contact.noContactsFound') }}</p>
      </div>
    </div>

    <div
      v-if="totalPages > 1"
      class="flex shrink-0 items-center justify-between border-t border-border px-3 py-1.5"
    >
      <span class="text-xs tabular-nums text-muted-foreground">{{ page }} / {{ totalPages }}</span>
      <div class="flex items-center gap-1">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          class="size-7"
          :disabled="page <= 1"
          :aria-label="$t('globals.messages.previousPage')"
          @click="page -= 1"
        >
          <ChevronLeft class="size-4" />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          class="size-7"
          :disabled="page >= totalPages"
          :aria-label="$t('globals.messages.nextPage')"
          @click="page += 1"
        >
          <ChevronRight class="size-4" />
        </Button>
      </div>
    </div>
  </div>

  <CreateContactDialog v-model:open="showCreateDialog" @created="onContactCreated" />
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Skeleton } from '@shared-ui/components/ui/skeleton'
import { Avatar, AvatarImage, AvatarFallback } from '@shared-ui/components/ui/avatar'
import { Badge } from '@shared-ui/components/ui/badge'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select'
import SearchInput from '@shared-ui/components/SearchInput.vue'
import { Button } from '@shared-ui/components/ui/button'
import { ArrowDownWideNarrow, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@shared-ui/components/ui/popover'
import { useDebounceFn } from '@vueuse/core'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { formatPersonName, formatPersonInitials } from '@shared-ui/utils/string'
import CreateContactDialog from './CreateContactDialog.vue'
import api from '@main/api'

const contacts = ref([])
const loading = ref(false)
const page = ref(1)
const perPage = ref(15)
const totalPages = ref(0)
const searchTerm = ref('')
const orderByField = ref('users.created_at')
const orderByDirection = ref('desc')
const showCreateDialog = ref(false)
const emitter = useEmitter()
const router = useRouter()
const route = useRoute()
let fetchRequestId = 0

const activeContactId = computed(() => Number(route.params.id) || null)

const openCreateDialog = () => {
  showCreateDialog.value = true
}

defineExpose({ openCreateDialog })

const fetchContactsDebounced = useDebounceFn(() => {
  if (page.value === 1) {
    fetchContacts()
  } else {
    page.value = 1
  }
}, 300)

const fetchContacts = async () => {
  const requestId = ++fetchRequestId
  loading.value = true
  let filterJSON = ''
  if (searchTerm.value) {
    filterJSON = JSON.stringify({
      logic: 'OR',
      rules: ['email', 'phone_number', 'full_name'].map((field) => ({
        model: 'users',
        field,
        operator: 'ilike',
        value: searchTerm.value
      }))
    })
  }
  try {
    const response = await api.getContacts({
      page: page.value,
      page_size: perPage.value,
      filters: filterJSON,
      order: orderByDirection.value,
      order_by: orderByField.value
    })
    if (requestId !== fetchRequestId) return
    contacts.value = response.data.data.results
    totalPages.value = response.data.data.total_pages
  } catch (error) {
    if (requestId !== fetchRequestId) return
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    if (requestId === fetchRequestId) loading.value = false
  }
}

const onContactCreated = (contact) => {
  showCreateDialog.value = false
  router.push({ name: 'contact-detail', params: { id: contact.id } })
}

const refreshContacts = (data) => {
  if (data?.model !== 'contact') return
  if (data.deletedId) {
    contacts.value = contacts.value.filter((contact) => contact.id !== data.deletedId)
  }
  fetchContacts()
}

watch([page, perPage], fetchContacts)

onMounted(() => {
  fetchContacts()
  emitter.on(EMITTER_EVENTS.REFRESH_LIST, refreshContacts)
})

onUnmounted(() => {
  emitter.off(EMITTER_EVENTS.REFRESH_LIST, refreshContacts)
})
</script>
