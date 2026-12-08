<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <button
        type="button"
        class="flex size-5 shrink-0 items-center justify-center rounded-full border border-border text-muted-foreground transition-colors hover:bg-surface-2 hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
        :aria-label="t('globals.messages.add')"
      >
        <Plus class="size-3" />
      </button>
    </PopoverTrigger>
    <PopoverContent align="start" class="w-64 p-2" @open-auto-focus.prevent="focusInput">
      <div class="mb-2 flex items-center gap-1">
        <button
          v-for="option in fieldOptions"
          :key="option.value"
          type="button"
          class="rounded px-2 py-0.5 text-xs transition-colors"
          :class="
            field === option.value
              ? 'bg-surface-2 font-medium text-ink'
              : 'text-muted-foreground hover:bg-surface-2 hover:text-foreground'
          "
          @click="field = option.value"
        >
          {{ option.label }}
        </button>
      </div>
      <Input
        ref="inputRef"
        :model-value="query"
        class="h-8 text-xs"
        :placeholder="t('conversation.searchContact')"
        @update:model-value="onQueryInput"
        @keydown="handleKeydown"
      />
      <button
        v-if="typedEmail"
        type="button"
        class="mt-1 flex w-full items-center gap-1.5 rounded px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent"
        @click="add(typedEmail)"
      >
        <Plus class="size-3 shrink-0" />
        <span class="truncate font-mono">{{ typedEmail }}</span>
      </button>
      <ContactSearchResults
        inline
        :results="searchResults"
        :highlighted-index="highlightedIndex"
        @select="add(contactEmail($event))"
      >
        <template #default="{ contact }">
          <div class="min-w-0">
            <p class="truncate text-[13px] font-medium">{{ formatPersonName(contact) }}</p>
            <p class="truncate text-xs text-muted-foreground">{{ contact.email }}</p>
          </div>
        </template>
      </ContactSearchResults>
    </PopoverContent>
  </Popover>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus } from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@shared-ui/components/ui/popover'
import { Input } from '@shared-ui/components/ui/input'
import ContactSearchResults from '@/features/conversation/ContactSearchResults.vue'
import { useContactSearch } from '@/features/conversation/useContactSearch.js'
import { formatPersonName, validateEmail } from '@shared-ui/utils/string'

const props = defineProps({
  field: { type: String, default: 'to' }
})
const emit = defineEmits(['select'])

const { t } = useI18n()
const open = ref(false)
const field = ref(props.field)
const query = ref('')
const inputRef = ref(null)

const fieldOptions = computed(() => [
  { value: 'to', label: t('globals.terms.to') },
  { value: 'cc', label: t('replyBox.cc') },
  { value: 'bcc', label: t('replyBox.bcc') }
])

const typedEmail = computed(() => {
  const value = query.value.trim()
  return value && validateEmail(value) ? value : ''
})

const contactEmail = (contact) => contact.email || ''

const add = (email) => {
  if (!email) return
  emit('select', { field: field.value, email })
  open.value = false
}

const focusInput = () => nextTick(() => inputRef.value?.$el?.focus())

const onQueryInput = (value) => {
  query.value = value
  handleSearchContacts()
}

const handleKeydown = (event) => {
  if (event.key === 'Enter' && typedEmail.value && highlightedIndex.value < 0) {
    event.preventDefault()
    add(typedEmail.value)
    return
  }
  handleSearchKeydown(event)
}

watch(open, (isOpen) => {
  if (!isOpen) return
  field.value = props.field
  query.value = ''
  clearSearchResults()
  focusInput()
})

const {
  searchResults,
  highlightedIndex,
  handleSearchContacts,
  handleSearchKeydown,
  clearSearchResults
} = useContactSearch({
  getQuery: () => query.value,
  filterResults: (contact) => contact.email,
  onSelect: (contact) => add(contact.email)
})
</script>
