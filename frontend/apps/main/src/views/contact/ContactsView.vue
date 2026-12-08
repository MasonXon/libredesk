<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageTitleBar
      :title="$t('contact.allContacts')"
      :action-label="canCreate ? $t('contact.new') : ''"
      :action-icon="Plus"
      @action="contactsList?.openCreateDialog()"
    />
    <ContactList>
      <ContactsList ref="contactsList" />
    </ContactList>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Plus } from 'lucide-vue-next'
import PageTitleBar from '@/components/layout/PageTitleBar.vue'
import ContactsList from '@/features/contact/ContactsList.vue'
import ContactList from '@/layouts/contact/ContactList.vue'
import { useUserStore } from '@/stores/user'

const contactsList = ref(null)
const userStore = useUserStore()
const canCreate = computed(() => userStore.can('contacts:write'))
</script>
