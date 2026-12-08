<template>
  <div class="flex min-h-full flex-col">
    <!-- Main Content Area -->
    <div class="pb-4">
      <div class="mb-2.5 flex w-full flex-wrap items-center gap-2.5">
        <!-- Search Input -->
        <SearchInput
          class="min-w-0 max-w-sm flex-1"
          input-class="h-8"
          v-model="searchTerm"
          :placeholder="$t('globals.messages.searchByNameEmailOrPhone')"
          :clear-label="$t('globals.messages.clearSearch')"
          @update:model-value="fetchContactsDebounced"
        />

        <!-- Order By Popover -->
        <Popover>
          <PopoverTrigger as-child>
            <Button
              type="button"
              variant="outline"
              size="icon"
              class="size-8"
              :aria-label="$t('globals.messages.sortBy')"
            >
              <ArrowDownWideNarrow size="16" class="text-muted-foreground cursor-pointer" />
            </Button>
          </PopoverTrigger>
          <PopoverContent class="w-[200px] p-4 flex flex-col gap-4">
            <!-- order by field -->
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

            <!-- order by direction -->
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

      <!-- Loading State -->
      <div
        v-if="loading"
        class="w-full divide-y divide-border overflow-hidden rounded-xl border border-border bg-card"
      >
        <div v-for="i in perPage" :key="i" class="flex items-center gap-3 px-4 py-3">
          <Skeleton class="size-8 rounded-full" />
          <div class="space-y-1.5">
            <Skeleton class="h-3 w-[160px]" />
            <Skeleton class="h-3 w-[140px]" />
          </div>
        </div>
      </div>

      <!-- Loaded State -->
      <template v-else>
        <div
          v-if="contacts.length"
          class="w-full divide-y divide-border overflow-hidden rounded-xl border border-border bg-card"
        >
          <router-link
            v-for="contact in contacts"
            :key="contact.id"
            :to="{ name: 'contact-detail', params: { id: contact.id } }"
            class="flex items-center gap-3 px-4 py-3 transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring can-hover:hover:bg-surface-2"
          >
            <Avatar class="size-8 shrink-0 border">
              <AvatarImage :src="contact.avatar_url || ''" />
              <AvatarFallback class="text-[11px] font-medium">
                {{ getInitials(contact.first_name, contact.last_name) }}
              </AvatarFallback>
            </Avatar>

            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <h4 class="truncate text-[13px] font-semibold text-ink">
                  {{ contact.first_name }} {{ contact.last_name }}
                </h4>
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
              </div>
              <p class="truncate text-xs text-muted-foreground">
                {{ contact.email }}
              </p>
            </div>

            <div
              v-if="contact.external_user_id"
              class="flex max-w-[180px] shrink-0 items-center gap-1 text-xs text-muted-foreground"
            >
              <IdCardIcon size="12" class="shrink-0" />
              <span class="truncate">{{ contact.external_user_id }}</span>
            </div>
          </router-link>
        </div>
        <div
          v-else
          class="flex h-32 w-full items-center justify-center rounded-xl border border-border bg-card"
        >
          <p class="text-sm text-muted-foreground">{{ $t('contact.noContactsFound') }}</p>
        </div>
      </template>
    </div>

    <PaginationBar v-model:page="page" v-model:per-page="perPage" :total-pages="totalPages" />
  </div>

  <CreateContactDialog v-model:open="showCreateDialog" @created="onContactCreated" />
</template>

<script setup>
import { ref, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Skeleton } from '@shared-ui/components/ui/skeleton'
import { Avatar, AvatarImage, AvatarFallback } from '@shared-ui/components/ui/avatar'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select'
import SearchInput from '@shared-ui/components/SearchInput.vue'
import { Button } from '@shared-ui/components/ui/button'
import { ArrowDownWideNarrow, IdCardIcon } from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@shared-ui/components/ui/popover'
import { useDebounceFn } from '@vueuse/core'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useEmitter } from '@main/composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import PaginationBar from '@main/components/pagination/PaginationBar.vue'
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
const total = ref(0)
const showCreateDialog = ref(false)
const emitter = useEmitter()
const router = useRouter()
let fetchRequestId = 0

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
  if (searchTerm.value && searchTerm.value.length >= 3) {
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
    total.value = response.data.data.total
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

const getInitials = (firstName, lastName) => {
  return `${firstName?.[0] || ''}${lastName?.[0] || ''}`.toUpperCase()
}

const onContactCreated = (contact) => {
  router.push({ name: 'contact-detail', params: { id: contact.id } })
}

watch([page, perPage], fetchContacts)

onMounted(() => {
  fetchContacts()
})
</script>
