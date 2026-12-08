<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageTitleBar
      :title="$t('contact.allContacts')"
      :action-label="canCreate ? $t('contact.new') : ''"
      :action-icon="Plus"
      @action="contactsList?.openCreateDialog()"
    />

    <div class="flex min-h-0 flex-1 gap-2.5 px-2.5 pb-2.5">
      <div
        class="flex w-[340px] shrink-0 flex-col overflow-hidden rounded-xl border border-border bg-card"
      >
        <ContactsList ref="contactsList" />
      </div>

      <div
        class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-xl border border-border bg-card"
      >
        <router-view v-if="isDetailOpen" />
        <div v-else class="flex h-full flex-col items-center justify-center gap-2 px-6 text-center">
          <div class="grid size-10 place-items-center rounded-full bg-surface-2">
            <ContactRound class="size-5 text-muted-foreground" aria-hidden="true" />
          </div>
          <p class="text-sm font-medium text-ink">{{ $t('contact.selectPrompt') }}</p>
          <p class="max-w-xs text-xs text-muted-foreground">
            {{ $t('contact.selectPromptHint') }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ContactRound, Plus } from 'lucide-vue-next'
import PageTitleBar from '@/components/layout/PageTitleBar.vue'
import ContactsList from '@/features/contact/ContactsList.vue'
import { useUserStore } from '@/stores/user'

const route = useRoute()
const contactsList = ref(null)
const userStore = useUserStore()
const canCreate = computed(() => userStore.can('contacts:write'))
const isDetailOpen = computed(() => route.name === 'contact-detail')
</script>
