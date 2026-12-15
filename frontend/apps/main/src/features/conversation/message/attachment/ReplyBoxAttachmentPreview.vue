<template>
  <div class="flex flex-wrap">
    <TransitionGroup name="attachment-list" tag="div" class="flex flex-wrap gap-1.5">
      <div
        v-for="attachment in allAttachments"
        :key="attachment.uuid || attachment.tempId"
        class="group flex h-6 max-w-[16rem] items-center gap-1.5 rounded-md border border-border bg-surface-2 px-1.5 transition-colors duration-150 hover:bg-surface-3"
      >
        <DotLoader v-if="attachment.loading" class="shrink-0" />
        <PaperclipIcon v-else size="12" class="shrink-0 text-muted-foreground" />

        <Tooltip>
          <TooltipTrigger as-child>
            <div class="min-w-0 truncate text-[11px] font-medium leading-none text-ink">
              {{ getAttachmentName(attachment.filename) }}
              <span class="ml-1 text-[10px] font-normal text-muted-foreground">
                {{ formatBytes(attachment.size) }}
              </span>
            </div>
          </TooltipTrigger>
          <TooltipContent>
            <p class="text-sm">{{ attachment.filename }}</p>
          </TooltipContent>
        </Tooltip>

        <button
          v-if="!attachment.loading"
          type="button"
          @click.prevent="onDelete(attachment.uuid)"
          class="shrink-0 text-muted-foreground transition-colors duration-150 hover:text-destructive focus:outline-none"
          :title="$t('globals.terms.remove')"
        >
          <X size="12" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { formatBytes } from '@shared-ui/utils/file'
import { X, Paperclip as PaperclipIcon } from 'lucide-vue-next'
import { DotLoader } from '@shared-ui/components/ui/loader'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'

const props = defineProps({
  attachments: {
    type: Array,
    required: true
  },
  uploadingFiles: {
    type: Array,
    default: () => []
  },
  onDelete: {
    type: Function,
    required: true
  }
})

const allAttachments = computed(() => [
  ...props.uploadingFiles.map((file, i) => ({
    tempId: `${file.name}-${i}`,
    filename: file.name,
    size: file.size,
    loading: true
  })),
  ...props.attachments
])

const getAttachmentName = (name) => {
  if (!name) return ''
  return name.length > 20 ? name.substring(0, 17) + '...' : name
}
</script>

<style scoped>
.attachment-list-move,
.attachment-list-enter-active,
.attachment-list-leave-active {
  transition:
    opacity 200ms cubic-bezier(0.23, 1, 0.32, 1),
    transform 200ms cubic-bezier(0.23, 1, 0.32, 1);
}

.attachment-list-enter-from,
.attachment-list-leave-to {
  opacity: 0;
  transform: translateX(10px);
}

.attachment-list-leave-active {
  position: absolute;
}
</style>
