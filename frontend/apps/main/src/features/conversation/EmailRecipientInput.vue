<template>
  <div class="relative min-w-0 flex-1">
    <TagsInput
      :id="id"
      :model-value="tags"
      duplicate
      :class="['min-h-9 w-full bg-card', $attrs.class]"
      @update:model-value="updateTags"
    >
      <TagsInputItem v-for="tag in tags" :key="tag" :value="tag">
        <TagsInputItemText />
        <TagsInputItemDelete />
      </TagsInputItem>
      <TagsInputInput
        ref="inputRef"
        :value="draft"
        :placeholder="placeholder"
        class="w-full min-w-0"
        @input="handleInput"
        @keydown="handleKeydown"
        @blur="handleBlur"
      />
    </TagsInput>
    <ContactSearchResults
      :results="searchResults"
      :highlighted-index="highlightedIndex"
      @mousedown="handleSuggestionMouseDown"
      @select="handleSelectContact"
    >
      <template #default="{ contact }">
        <div>
          <p class="font-medium">{{ contact.first_name }} {{ contact.last_name }}</p>
          <p class="text-xs text-muted-foreground">{{ contact.email }}</p>
        </div>
      </template>
    </ContactSearchResults>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import {
  TagsInput,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText
} from '@shared-ui/components/ui/tags-input'
import ContactSearchResults from '@/features/conversation/ContactSearchResults.vue'
import { useContactSearch } from '@/features/conversation/useContactSearch.js'

defineOptions({ inheritAttrs: false })

const props = defineProps({
  modelValue: { type: String, default: '' },
  id: { type: String, default: undefined },
  placeholder: { type: String, default: '' }
})
const emit = defineEmits(['update:modelValue', 'blur'])

const tags = computed(() => splitRecipients(props.modelValue))
const draft = ref('')
const inputRef = ref(null)
let selectingContact = false

function splitRecipients(value) {
  return value.split(',').map((recipient) => recipient.trim()).filter(Boolean)
}

function emitRecipients(values) {
  const recipients = values
    .flatMap((value) => splitRecipients(value))
    .filter((recipient, index, all) => all.indexOf(recipient) === index)
  emit('update:modelValue', recipients.join(', '))
}

function updateTags(values) {
  emitRecipients(values)
}

function handleInput(event) {
  draft.value = event.target.value
  handleSearchContacts()
}

function handleBlur(event) {
  if (selectingContact) return
  commitDraft()
  clearSearchResults()
  emit('blur', event)
}

function handleKeydown(event) {
  if (event.key === 'Escape' && searchResults.value.length) {
    event.stopPropagation()
    clearSearchResults()
    return
  }
  if (event.key === 'Enter' && draft.value && highlightedIndex.value < 0) return
  handleSearchKeydown(event)
}

function handleSuggestionMouseDown() {
  selectingContact = true
}

function handleSelectContact(contact) {
  selectContact(contact)
}

function commitDraft() {
  if (draft.value) {
    emitRecipients([...tags.value, draft.value])
    draft.value = ''
  }
}

watch(
  () => props.modelValue,
  () => {
    draft.value = ''
    clearSearchResults()
  }
)

const {
  searchResults,
  highlightedIndex,
  handleSearchContacts,
  handleSearchKeydown,
  selectContact,
  clearSearchResults
} = useContactSearch({
  getQuery: () => draft.value,
  filterResults: (contact) => contact.email,
  onSelect: (contact) => {
    emitRecipients([...tags.value, contact.email])
    draft.value = ''
    selectingContact = false
    nextTick(() => {
      inputRef.value?.$el?.focus()
    })
  }
})

const focus = () => inputRef.value?.$el?.focus()
defineExpose({ focus })
</script>
