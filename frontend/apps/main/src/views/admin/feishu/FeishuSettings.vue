<template>
  <AdminSplitLayout>
    <template #content>
      <LoadingOverlay :loading="isLoading">
        <form class="max-w-2xl space-y-6" @submit.prevent="save">
          <div class="flex items-start justify-between gap-4">
            <div class="space-y-1">
              <p class="text-sm font-semibold text-foreground">
                {{ $t('admin.feishu.enabled') }}
              </p>
              <p class="text-xs text-muted-foreground">
                {{ $t('admin.feishu.enabledDescription') }}
              </p>
            </div>
            <Switch
              class="shrink-0"
              :checked="form.enabled"
              :aria-label="$t('admin.feishu.enabled')"
              @update:checked="form.enabled = $event"
            />
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div class="space-y-2">
              <Label for="feishu-name">{{ $t('admin.feishu.name') }}</Label>
              <Input
                id="feishu-name"
                v-model="form.name"
                :placeholder="$t('admin.feishu.namePlaceholder')"
              />
            </div>
            <div class="space-y-2">
              <Label for="feishu-app-id">{{ $t('admin.feishu.appId') }}</Label>
              <Input
                id="feishu-app-id"
                v-model="form.app_id"
                :placeholder="$t('admin.feishu.appIdPlaceholder')"
              />
            </div>
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div class="space-y-2">
              <Label for="feishu-app-secret">{{ $t('admin.feishu.appSecret') }}</Label>
              <Input
                id="feishu-app-secret"
                v-model="form.app_secret"
                type="password"
                :placeholder="$t('admin.feishu.appSecretPlaceholder')"
              />
            </div>
            <div class="space-y-2">
              <Label>{{ $t('admin.feishu.region') }}</Label>
              <Select v-model="form.base_url">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="https://open.feishu.cn">
                      {{ $t('admin.feishu.regionFeishu') }}
                    </SelectItem>
                    <SelectItem value="https://open.larksuite.com">
                      {{ $t('admin.feishu.regionLark') }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
          </div>

          <div class="space-y-2">
            <Label for="feishu-callback-url">{{ $t('admin.feishu.callbackURL') }}</Label>
            <div class="flex items-center gap-2">
              <Input
                id="feishu-callback-url"
                :model-value="form.redirect_uri"
                readonly
                class="cursor-default bg-muted font-mono text-xs text-muted-foreground focus-visible:border-border-strong focus-visible:ring-0"
              />
              <CopyButton :text="form.redirect_uri" :aria-label="$t('globals.terms.copy')" />
            </div>
            <p class="text-xs text-muted-foreground">
              {{ $t('admin.feishu.callbackDescription') }}
            </p>
          </div>

          <div class="flex items-center gap-3">
            <Button type="submit" :isLoading="isSaving">
              {{ $t('globals.messages.save') }}
            </Button>
            <Button type="button" variant="outline" :isLoading="isTesting" @click="testConnection">
              {{ $t('admin.feishu.testConnection') }}
            </Button>
          </div>
        </form>
      </LoadingOverlay>
    </template>

    <template #help>
      <p>{{ $t('admin.feishu.help.description') }}</p>
      <p>{{ $t('admin.feishu.help.detail') }}</p>
    </template>
  </AdminSplitLayout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '@main/api'
import AdminSplitLayout from '@main/layouts/admin/AdminSplitLayout.vue'
import LoadingOverlay from '@main/components/layout/LoadingOverlay.vue'
import CopyButton from '@/components/button/CopyButton.vue'
import { Button } from '@shared-ui/components/ui/button'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import { Switch } from '@shared-ui/components/ui/switch'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const { t } = useI18n()
const emitter = useEmitter()
const isLoading = ref(false)
const isSaving = ref(false)
const isTesting = ref(false)
const form = ref({
  id: 0,
  name: 'Feishu',
  app_id: '',
  app_secret: '',
  base_url: 'https://open.feishu.cn',
  enabled: false,
  has_secret: false,
  redirect_uri: ''
})

const load = async () => {
  try {
    isLoading.value = true
    const { data } = await api.getFeishuApp()
    form.value = { ...form.value, ...data.data }
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
}

const save = async () => {
  if (isSaving.value) return
  if (!form.value.app_id.trim()) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: t('admin.feishu.required')
    })
    return
  }
  if (!form.value.has_secret && !form.value.app_secret.trim()) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: t('admin.feishu.required')
    })
    return
  }
  try {
    isSaving.value = true
    const { data } = await api.saveFeishuApp(form.value)
    form.value = { ...form.value, ...data.data }
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('admin.feishu.saved')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isSaving.value = false
  }
}

const testConnection = async () => {
  if (isTesting.value) return
  try {
    isTesting.value = true
    await api.testFeishuApp(form.value)
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('admin.feishu.testSuccess')
    })
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isTesting.value = false
  }
}

onMounted(load)
</script>
