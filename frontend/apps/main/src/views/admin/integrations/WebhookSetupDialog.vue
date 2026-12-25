<template>
  <Dialog :open="open" @update:open="onOpenChange">
    <DialogContent class="sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{{ t('admin.integrations.webhookSetup.title') }}</DialogTitle>
        <DialogDescription>
          {{
            t('admin.integrations.webhookSetup.description', {
              provider:
                provider === 'gitlab'
                  ? t('admin.integrations.gitlab')
                  : provider === 'scion'
                    ? t('admin.integrations.scion')
                    : t('admin.integrations.github')
            })
          }}
        </DialogDescription>
      </DialogHeader>

      <div class="space-y-4">
        <div class="space-y-2">
          <Label :for="webhookUrlId" class="text-muted-foreground">
            {{ t('admin.integrations.webhookUrl') }}
          </Label>
          <div class="flex items-center gap-2">
            <Input
              :id="webhookUrlId"
              :model-value="webhookUrl"
              readonly
              class="cursor-default bg-muted font-mono text-xs text-muted-foreground focus-visible:border-border-strong focus-visible:ring-0"
            />
            <CopyButton :text="webhookUrl" :disabled="!webhookUrl" />
          </div>
        </div>

        <div class="space-y-2">
          <Label :for="webhookSecretId" class="text-muted-foreground">
            {{ t('admin.integrations.webhookSecret') }}
          </Label>
          <div class="flex items-center gap-2">
            <Input
              :id="webhookSecretId"
              :model-value="maskedWebhookSecret"
              type="password"
              readonly
              autocomplete="new-password"
              class="cursor-default bg-muted font-mono text-xs text-muted-foreground focus-visible:border-border-strong focus-visible:ring-0"
            />
            <CopyButton :text="webhookSecret" :disabled="!webhookSecret" />
          </div>
          <p class="ui-description">{{ t('admin.integrations.webhookSetup.secretHint') }}</p>
        </div>

        <div class="rounded-md border border-border bg-muted/30 p-4 text-sm text-muted-foreground">
          <p>{{ t('admin.integrations.webhookInstructions.direction') }}</p>
          <ul class="mt-3 list-disc space-y-1 pl-5">
            <li>
              {{
                provider === 'gitlab'
                  ? t('admin.integrations.webhookInstructions.gitlab')
                  : provider === 'scion'
                    ? t('admin.integrations.webhookInstructions.scion')
                    : t('admin.integrations.webhookInstructions.github')
              }}
            </li>
            <li>{{ t('admin.integrations.webhookInstructions.contentType') }}</li>
            <li>{{ t('admin.integrations.webhookInstructions.rootUrl') }}</li>
          </ul>
        </div>
      </div>

      <DialogFooter>
        <Button type="button" @click="$emit('done')">
          {{ t('admin.integrations.webhookSetup.done') }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script setup>
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@shared-ui/components/ui/dialog'
import { Button } from '@shared-ui/components/ui/button'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import CopyButton from '@/components/button/CopyButton.vue'

const props = defineProps({
  open: {
    type: Boolean,
    default: false
  },
  provider: {
    type: String,
    required: true
  },
  webhookUrl: {
    type: String,
    default: ''
  },
  webhookSecret: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['done'])

const { t } = useI18n()

const webhookUrlId = useId()
const webhookSecretId = useId()
const maskedWebhookSecret = computed(() =>
  props.webhookSecret ? '\u2022'.repeat(16) : ''
)

const onOpenChange = (value) => {
  if (!value) emit('done')
}
</script>
