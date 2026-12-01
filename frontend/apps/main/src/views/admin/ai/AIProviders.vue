<template>
  <AdminSplitLayout>
    <template #content>
      <LoadingOverlay :loading="isLoading" reserve-height>
        <div class="space-y-6">
          <Card v-for="section in sections" :key="section.type">
            <CardHeader class="flex flex-row items-start justify-between gap-4">
              <div class="space-y-1.5">
                <CardTitle>{{ section.title }}</CardTitle>
                <CardDescription>{{ section.description }}</CardDescription>
              </div>
              <Button size="sm" @click="openCreate(section.type)">
                {{ t('admin.ai.newProvider') }}
              </Button>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{{ t('globals.terms.name') }}</TableHead>
                    <TableHead>{{ t('globals.terms.model') }}</TableHead>
                    <TableHead>{{ t('admin.ai.defaultProvider') }}</TableHead>
                    <TableHead class="text-right">
                      <span class="sr-only">{{ t('admin.ai.actions') }}</span>
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <TableRow v-for="provider in section.providers" :key="provider.id">
                    <TableCell class="font-medium">{{ provider.name }}</TableCell>
                    <TableCell class="font-mono text-xs">{{ provider.config.model }}</TableCell>
                    <TableCell>
                      <Badge v-if="provider.is_default" variant="secondary" class="text-xs">
                        {{ t('admin.ai.defaultProvider') }}
                      </Badge>
                    </TableCell>
                    <TableCell class="p-2 text-right">
                      <ProviderRowActions
                        :provider="provider"
                        @edit="openEdit(section.type, $event)"
                      />
                    </TableCell>
                  </TableRow>
                  <TableRow v-if="!section.providers.length">
                    <TableCell :colspan="4" class="py-6 text-sm text-muted-foreground">
                      {{ t('admin.ai.noProviders') }}
                    </TableCell>
                  </TableRow>
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </div>
      </LoadingOverlay>

      <Dialog v-model:open="dialogOpen">
        <DialogContent class="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {{ editing ? t('admin.ai.editProvider') : t('admin.ai.newProvider') }}
            </DialogTitle>
          </DialogHeader>
          <ProviderForm
            v-if="dialogOpen"
            :key="formKey"
            :type="activeType"
            :provider-id="editing ? editing.id : 0"
            @saved="onSaved"
          />
        </DialogContent>
      </Dialog>
    </template>

    <template #help>
      <p>{{ t('admin.ai.providersHelp') }}</p>
      <a
        href="https://docs.libredesk.io/configuration/ai#providers"
        target="_blank"
        rel="noopener noreferrer"
        class="link-style"
      >
        {{ t('globals.terms.learnMore') }}
      </a>
    </template>
  </AdminSplitLayout>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AdminSplitLayout from '@/layouts/admin/AdminSplitLayout.vue'
import LoadingOverlay from '@main/components/layout/LoadingOverlay.vue'
import ProviderForm from '@/features/admin/ai/ProviderForm.vue'
import ProviderRowActions from '@/features/admin/ai/ProviderRowActions.vue'
import { Button } from '@shared-ui/components/ui/button'
import { Badge } from '@shared-ui/components/ui/badge'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle
} from '@shared-ui/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@shared-ui/components/ui/table'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@shared-ui/components/ui/dialog'
import { useEmitter } from '@/composables/useEmitter'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import api from '@/api'

const { t } = useI18n()
const emitter = useEmitter()
const isLoading = ref(false)
const dialogOpen = ref(false)
const activeType = ref('completion')
const editing = ref(null)
const formKey = ref(0)
const providersByType = ref({ completion: [], embedding: [] })

const sections = computed(() => [
  {
    type: 'completion',
    title: t('admin.ai.completion'),
    description: t('admin.ai.completionDescription'),
    providers: providersByType.value.completion
  },
  {
    type: 'embedding',
    title: t('admin.ai.embedding'),
    description: t('admin.ai.embeddingDescription'),
    providers: providersByType.value.embedding
  }
])

const fetchAll = async () => {
  try {
    isLoading.value = true
    const [completion, embedding] = await Promise.all([
      api.getAIProviders('completion'),
      api.getAIProviders('embedding')
    ])
    providersByType.value = {
      completion: completion.data.data || [],
      embedding: embedding.data.data || []
    }
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
}

const openCreate = (type) => {
  activeType.value = type
  editing.value = null
  formKey.value++
  dialogOpen.value = true
}

const openEdit = (type, provider) => {
  activeType.value = type
  editing.value = provider
  formKey.value++
  dialogOpen.value = true
}

const onSaved = () => {
  dialogOpen.value = false
  fetchAll()
}

const refreshHandler = (data) => {
  if (data?.model === 'ai_providers') fetchAll()
}

onMounted(() => {
  fetchAll()
  emitter.on(EMITTER_EVENTS.REFRESH_LIST, refreshHandler)
})

onUnmounted(() => {
  emitter.off(EMITTER_EVENTS.REFRESH_LIST, refreshHandler)
})
</script>
