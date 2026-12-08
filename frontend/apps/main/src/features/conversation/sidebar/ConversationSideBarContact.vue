<template>
  <div class="min-w-0 border-b border-border px-3.5 pb-2.5 pt-3 text-sm">
    <router-link
      v-if="userStore.can('contacts:read') && conversation?.contact_id"
      :to="{ name: 'contact-detail', params: { id: conversation.contact_id } }"
      class="block min-w-0 truncate text-base font-bold tracking-[-0.01em] hover:underline"
    >
      {{ formatPersonName(conversation?.contact, { contact: true }) }}
    </router-link>
    <span v-else class="block min-w-0 truncate text-base font-bold tracking-[-0.01em]">
      {{ formatPersonName(conversation?.contact, { contact: true }) }}
    </span>
    <div class="mt-1 flex min-w-0 items-center gap-1.5">
      <Tooltip v-if="isLivechat">
        <TooltipTrigger as-child>
          <ShieldCheck v-if="isVerified" size="14" class="flex-shrink-0 text-success" />
          <ShieldQuestion v-else size="14" class="flex-shrink-0 text-warning-600" />
        </TooltipTrigger>
        <TooltipContent>{{
          isVerified ? t('contact.identityVerified') : t('contact.identityNotVerified')
        }}</TooltipContent>
      </Tooltip>
      <span
        v-if="conversation?.contact?.email"
        class="min-w-0 truncate font-mono text-[13px] text-muted-foreground"
        :title="conversation.contact.email"
      >
        {{ conversation.contact.email }}
      </span>
      <span v-else class="truncate text-[13px] text-muted-foreground">
        {{ t('conversation.sidebar.emailNotAvailable') }}
      </span>
      <CopyButton
        v-if="conversation?.contact?.email"
        :text="conversation.contact.email"
        class="h-6 w-6 shrink-0 [&_svg]:h-3.5 [&_svg]:w-3.5"
      />
    </div>
    <p class="mt-1 truncate text-[13px] text-muted-foreground" :title="phoneNumber">
      {{ phoneNumber }}
    </p>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import CopyButton from '@/components/button/CopyButton.vue'
import { ShieldCheck, ShieldQuestion } from 'lucide-vue-next'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import countries from '@shared-ui/constants/countries.js'
import { useConversationStore } from '@/stores/conversation'
import { useUserStore } from '@/stores/user'
import { useI18n } from 'vue-i18n'
import { formatPersonName } from '@shared-ui/utils/string'

const conversationStore = useConversationStore()
const conversation = computed(() => conversationStore.current)
const { t } = useI18n()
const userStore = useUserStore()

const phoneNumber = computed(() => {
  const countryCodeValue = conversation.value?.contact?.phone_number_country_code || ''
  const number = conversation.value?.contact?.phone_number || t('conversation.sidebar.phoneNotAvailable')
  if (!countryCodeValue) return number

  const country = countries.find((c) => c.iso_2 === countryCodeValue)
  if (!country) return number
  return `${country.calling_code} ${number}`
})

const isLivechat = computed(() => conversation.value?.inbox_channel === 'livechat')
const isVerified = computed(
  () => isLivechat.value && conversation.value?.contact?.type !== 'visitor'
)
</script>
