<template>
  <div
    class="relative flex min-h-10 shrink-0 flex-wrap items-center justify-between gap-y-1"
    @keydown.capture="emojiPickerPointerOpened = false"
    :class="{ 'items-end': isFullscreen }"
  >
    <Transition
      :css="emojiPickerPointerOpened"
      enter-active-class="transition-[opacity,transform] [transition-duration:125ms] ease-out motion-reduce:duration-100"
      enter-from-class="opacity-0 scale-[0.98] motion-reduce:scale-100"
      enter-to-class="opacity-100 scale-100"
      leave-active-class="transition-[opacity,transform] duration-100 ease-out"
      leave-from-class="opacity-100 scale-100"
      leave-to-class="opacity-0 scale-[0.98] motion-reduce:scale-100"
    >
      <EmojiPicker
        ref="emojiPickerRef"
        @close="isEmojiPickerVisible = false"
        @select="onSelectEmoji"
        class="origin-bottom-left absolute bottom-14 left-0 md:left-14 z-20"
        v-if="isEmojiPickerVisible"
      />
    </Transition>
    <div class="flex items-center gap-1">
      <input
        type="file"
        class="hidden"
        ref="attachmentInput"
        multiple
        :accept="attachmentAccept"
        @change="handleFileUpload"
      />
      <!-- <input
        type="file"
        class="hidden"
        ref="inlineImageInput"
        accept="image/*"
        @change="handleInlineImageUpload"
      /> -->
      <!-- Editor buttons -->
      <Tooltip>
        <TooltipTrigger as-child>
          <Toggle
            :class="ICON_BUTTON_CLASS"
            variant="outline"
            :aria-label="$t('globals.messages.attachFile')"
            @click="triggerFileUpload"
            :pressed="false"
          >
            <Paperclip class="h-3.5 w-3.5" />
          </Toggle>
        </TooltipTrigger>
        <TooltipContent>{{ $t('globals.messages.attachFile') }}</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger as-child>
          <Toggle
            :class="ICON_BUTTON_CLASS"
            variant="outline"
            :aria-label="$t('globals.messages.addEmoji')"
            ref="emojiTriggerRef"
            @click="toggleEmojiPicker"
            :pressed="isEmojiPickerVisible"
          >
            <Smile class="h-3.5 w-3.5" />
          </Toggle>
        </TooltipTrigger>
        <TooltipContent>{{ $t('globals.messages.addEmoji') }}</TooltipContent>
      </Tooltip>
      <Tooltip v-if="showMacro">
        <TooltipTrigger as-child>
          <Toggle
            :class="[ICON_BUTTON_CLASS, 'md:hidden']"
            variant="outline"
            :aria-label="$t('actions.applyMacro')"
            @click="openMacroPicker"
            :pressed="false"
          >
            <Zap class="h-3.5 w-3.5" />
          </Toggle>
        </TooltipTrigger>
        <TooltipContent>{{ $t('actions.applyMacro') }}</TooltipContent>
      </Tooltip>
      <Tooltip v-if="showWhatsAppTemplate">
        <TooltipTrigger as-child>
          <Toggle
            :class="ICON_BUTTON_CLASS"
            variant="outline"
            :aria-label="$t('globals.messages.sendTemplate')"
            @click="openTemplatePicker"
            :pressed="false"
          >
            <WhatsAppIcon class="h-3.5 w-3.5" />
          </Toggle>
        </TooltipTrigger>
        <TooltipContent>{{ $t('globals.messages.sendTemplate') }}</TooltipContent>
      </Tooltip>
      <Tooltip v-if="showGenerateReply">
        <TooltipTrigger as-child>
          <Toggle
            :class="ICON_BUTTON_CLASS"
            variant="outline"
            :pressed="false"
            :disabled="isGenerating"
            :aria-label="$t('replyBox.generateReply')"
            @click="emit('generateReply')"
          >
            <Loader2 v-if="isGenerating" class="h-3.5 w-3.5 animate-spin" />
            <Sparkles v-else class="h-3.5 w-3.5" />
          </Toggle>
        </TooltipTrigger>
        <TooltipContent>{{ $t('replyBox.generateReply') }}</TooltipContent>
      </Tooltip>
    </div>
    <div class="ml-auto flex items-center gap-2">
      <label
        v-if="canTogglePrivate"
        class="mr-3 flex shrink-0 cursor-pointer select-none items-center gap-1.5 text-xs text-muted-foreground"
      >
        <Checkbox
          :checked="isPrivate"
          @update:checked="emit('update:isPrivate', $event)"
        />
        {{ $t('globals.terms.privateNote') }}
      </label>
      <span
        class="hidden shrink-0 items-center gap-1 font-mono text-[11px] text-muted-foreground xl:inline-flex"
        :title="$t('editor.hint.newLineSend')"
      >
        <kbd class="inline-flex h-[22px] items-center rounded border border-border bg-surface-2 px-1">Ctrl</kbd>
        <span>+</span>
        <kbd class="inline-flex h-[22px] items-center justify-center rounded border border-border bg-surface-2 px-1">
          <CornerDownLeft class="size-3" aria-hidden="true" />
        </kbd>
        <span>{{ $t('globals.messages.send') }}</span>
      </span>
      <div class="flex items-center rounded-md shadow-sm">
        <Button
          class="h-7 max-md:h-11 px-3 text-xs"
          :class="{ 'rounded-r-none': showSendMenu }"
          @click="handleSend"
          :disabled="!enableSend"
          :isLoading="isSending"
          v-if="showSendButton"
        >
          {{ $t('globals.messages.send') }}
        </Button>
        <DropdownMenu v-if="showSendButton && showSendMenu">
          <DropdownMenuTrigger as-child>
            <Button
              class="h-7 max-md:h-11 px-1.5 text-xs rounded-l-none border-l border-primary-foreground/30 [&[data-state=open]>svg]:rotate-180"
              :disabled="!enableSend"
            >
              <ChevronDownIcon class="text-primary-foreground transition-transform" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuLabel>{{ $t('replyBox.sendAndSetAs') }}</DropdownMenuLabel>
            <DropdownMenuItem
              v-for="status in conversationStore.statusOptionsNoSnooze"
              :key="status.value"
              @click="handleSendAndSetStatus(status.label)"
            >
              {{ status.label }}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  </div>
</template>

<script setup>
const ICON_BUTTON_CLASS =
  'h-7 w-7 border-border/70 bg-background p-0 text-muted-foreground shadow-none max-md:min-h-11 max-md:min-w-11'

import { ref, computed, defineAsyncComponent } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { Button } from '@shared-ui/components/ui/button'
import { Toggle } from '@shared-ui/components/ui/toggle'
import { Checkbox } from '@shared-ui/components/ui/checkbox'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import { Paperclip, Smile, Zap, ChevronDownIcon, Sparkles, Loader2, CornerDownLeft } from 'lucide-vue-next'
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuItem,
  DropdownMenuContent,
  DropdownMenuLabel
} from '@shared-ui/components/ui/dropdown-menu'
import WhatsAppIcon from '@main/components/icons/WhatsAppIcon.vue'
import { useConversationStore } from '@main/stores/conversation'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { WHATSAPP_MEDIA_ACCEPT } from '@main/features/conversation/whatsappMedia'
import { MACROS_COMMAND, useCommandPalette } from '@main/features/command/useCommandPalette'

const EmojiPicker = defineAsyncComponent(async () => {
  const [mod] = await Promise.all([import('vue-emoji-lite'), import('vue-emoji-lite/style.css')])
  return mod.default
})

const attachmentInput = ref(null)
const isEmojiPickerVisible = ref(false)
const emojiPickerPointerOpened = ref(false)
const emojiPickerRef = ref(null)
const emojiTriggerRef = ref(null)
const emit = defineEmits(['emojiSelect', 'generateReply', 'update:isPrivate'])

const props = defineProps({
  isFullscreen: Boolean,
  isWhatsApp: Boolean,
  showWhatsAppTemplate: Boolean,
  isSending: Boolean,
  isGenerating: Boolean,
  enableSend: Boolean,
  handleSend: Function,
  handleSendAndSetStatus: Function,
  showSendButton: {
    type: Boolean,
    default: true
  },
  showGenerateReply: {
    type: Boolean,
    default: true
  },
  showMacro: {
    type: Boolean,
    default: true
  },
  showSendMenu: {
    type: Boolean,
    default: true
  },
  isPrivate: Boolean,
  canTogglePrivate: Boolean,
  handleFileUpload: Function,
  handleInlineImageUpload: Function
})

onClickOutside(
  emojiPickerRef,
  () => {
    isEmojiPickerVisible.value = false
  },
  { ignore: [emojiTriggerRef] }
)

const triggerFileUpload = () => {
  if (attachmentInput.value) {
    // Clear the value to allow the same file to be uploaded again.
    attachmentInput.value.value = ''
    attachmentInput.value.click()
  }
}

const toggleEmojiPicker = (event) => {
  emojiPickerPointerOpened.value = event.detail > 0
  isEmojiPickerVisible.value = !isEmojiPickerVisible.value
}

const conversationStore = useConversationStore()
const emitter = useEmitter()
const palette = useCommandPalette()

const attachmentAccept = computed(() => (props.isWhatsApp ? WHATSAPP_MEDIA_ACCEPT : undefined))

const openMacroPicker = () => {
  palette.openPalette({ parent: MACROS_COMMAND })
}

const openTemplatePicker = () => {
  emitter.emit(EMITTER_EVENTS.WHATSAPP_TEMPLATE_PICKER_OPEN)
}

function onSelectEmoji(emoji) {
  emit('emojiSelect', emoji)
}
</script>
