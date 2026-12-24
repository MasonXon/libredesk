<template>
  <div class="h-full relative">
    <Spinner v-if="isLoading" />

    <div v-else class="flex max-w-2xl flex-col gap-4">
      <div v-if="feishuEnabled" class="flex flex-col rounded-xl border border-border bg-card p-5">
        <div class="flex items-start justify-between gap-4">
          <div class="min-w-0 space-y-1">
            <p class="text-sm font-semibold text-foreground">
              {{ $t('account.feishu.title') }}
            </p>
            <p class="text-xs text-muted-foreground">
              {{ $t('account.feishu.description') }}
            </p>
            <p v-if="feishuBound && feishuDisplayName" class="text-xs text-muted-foreground">
              {{ $t('account.feishu.boundTo', { name: feishuDisplayName }) }}
            </p>
          </div>
          <Button
            v-if="!feishuBound"
            variant="outline"
            size="sm"
            class="shrink-0"
            :disabled="isUpdatingFeishu"
            @click="bindFeishu"
          >
            {{ $t('account.feishu.bind') }}
          </Button>
          <Button
            v-else
            variant="outline"
            size="sm"
            class="shrink-0"
            :disabled="isUpdatingFeishu"
            @click="unbindDialogOpen = true"
          >
            {{ $t('account.feishu.unbind') }}
          </Button>
        </div>
      </div>

      <div class="flex flex-col rounded-xl border border-border bg-card p-5">
        <div class="flex items-start justify-between gap-4">
          <div class="min-w-0 space-y-1">
            <p class="text-sm font-semibold text-foreground">
              {{ $t('globals.terms.browserNotification', 2) }}
            </p>
            <p v-if="browserPushDescription" class="text-xs text-muted-foreground">
              {{ browserPushDescription }}
            </p>
          </div>
          <DotLoader
            v-if="isUpdatingBrowserPush"
            role="status"
            :aria-label="$t('globals.terms.loading')"
          />
          <Switch
            v-else
            class="shrink-0"
            :checked="pushNotifications.enabled.value"
            :disabled="
              !pushNotifications.supported.value ||
              pushNotifications.permission.value === 'denied' ||
              !vapidPublicKey
            "
            :aria-label="$t('globals.terms.browserNotification', 2)"
            @update:checked="updateBrowserPush"
          />
        </div>

        <p v-if="!emailEnabled" class="mt-3 text-xs text-muted-foreground">
          {{ $t('notification.emailChannelDisabled') }}
        </p>

        <div class="mt-4 border-t border-border">
          <div
            class="grid grid-cols-4 items-center gap-2 py-2 text-xs font-medium text-muted-foreground sm:grid-cols-[minmax(0,1fr)_repeat(4,4.5rem)]"
          >
            <div class="hidden sm:block" />
            <div v-for="channel in channels" :key="channel.key" class="text-center">
              {{ $t(channel.labelKey) }}
            </div>
          </div>

          <div
            v-for="row in rows"
            :key="row.type"
            class="grid grid-cols-4 items-center gap-y-2 border-t border-border py-3 sm:grid-cols-[minmax(0,1fr)_repeat(4,4.5rem)]"
          >
            <div class="col-span-4 min-w-0 sm:col-span-1 sm:pr-4">
              <p class="text-sm text-foreground">{{ typeLabel(row.type) }}</p>
            </div>
            <div v-for="channel in channels" :key="channel.key" class="flex justify-center">
              <Switch
                :checked="row[channel.key]"
                :disabled="
                  (channel.key === 'email' && !emailEnabled) ||
                  (channel.key === 'feishu' && (!feishuEnabled || !feishuBound)) ||
                  pendingUpdates.has(preferenceKey(row.type, channel.key))
                "
                :aria-label="
                  $t('notification.channelToggleLabel', {
                    channel: $t(channel.labelKey),
                    type: typeLabel(row.type)
                  })
                "
                @update:checked="update(row, channel.key, $event)"
              />
            </div>
          </div>
        </div>

        <p v-if="!feishuEnabled" class="mt-3 text-xs text-muted-foreground">
          {{ $t('account.feishu.notConfigured') }}
        </p>
        <p v-else-if="!feishuBound" class="mt-3 text-xs text-muted-foreground">
          {{ $t('account.feishu.bindFirst') }}
        </p>
      </div>
    </div>

    <AlertDialog :open="unbindDialogOpen" @update:open="(v) => (unbindDialogOpen = v)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('account.feishu.unbindConfirmTitle') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('account.feishu.unbindConfirmDescription') }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('globals.messages.cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" @click="unbindFeishu">
            {{ $t('account.feishu.unbind') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script setup>
import { computed, ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Switch } from '@shared-ui/components/ui/switch'
import { Button } from '@shared-ui/components/ui/button'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle
} from '@shared-ui/components/ui/alert-dialog'
import { DotLoader } from '@shared-ui/components/ui/loader'
import { Spinner } from '@shared-ui/components/ui/spinner'
import { useEmitter } from '@/composables/useEmitter'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import api from '@/api'
import { usePushNotifications } from '@/composables/usePushNotifications'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const emitter = useEmitter()
const rows = ref([])
const isLoading = ref(true)
const emailEnabled = ref(true)
const vapidPublicKey = ref('')
const pendingUpdates = ref(new Set())
const isUpdatingBrowserPush = ref(false)
const isUpdatingFeishu = ref(false)
const unbindDialogOpen = ref(false)
const feishuBinding = ref({
  configured: false,
  bound: false,
  feishu_enabled: false,
  binding: null
})
const pushNotifications = usePushNotifications()

const channels = [
  { key: 'in_app', labelKey: 'globals.terms.inApp' },
  { key: 'email', labelKey: 'globals.terms.email' },
  { key: 'push', labelKey: 'globals.terms.browser' },
  { key: 'feishu', labelKey: 'globals.terms.feishu' }
]

const typeLabels = {
  assignment: 'notification.type.assignment',
  mention: 'notification.type.mention',
  conversation_reopened: 'notification.type.conversationReopened',
  new_reply: 'notification.type.newReply',
  new_reply_participating: 'notification.type.newReplyParticipating',
  sla_first_response_warning: 'notification.type.slaFirstResponseWarning',
  sla_first_response_breach: 'notification.type.slaFirstResponseBreach',
  sla_next_response_warning: 'notification.type.slaNextResponseWarning',
  sla_next_response_breach: 'notification.type.slaNextResponseBreach',
  sla_resolution_warning: 'notification.type.slaResolutionWarning',
  sla_resolution_breach: 'notification.type.slaResolutionBreach'
}

const typeLabel = (type) => (typeLabels[type] ? t(typeLabels[type]) : type)
const preferenceKey = (type, channel) => `${type}:${channel}`
const feishuEnabled = computed(() => feishuBinding.value.feishu_enabled)
const feishuBound = computed(() => feishuBinding.value.bound)
const feishuDisplayName = computed(() => feishuBinding.value.binding?.display_name || '')

const fetchPreferences = async () => {
  try {
    const [prefsResponse, feishuResponse] = await Promise.all([
      api.getNotificationPreferences(),
      api.getFeishuBinding()
    ])
    const prefs = prefsResponse.data.data
    emailEnabled.value = prefs.email_enabled
    vapidPublicKey.value = prefs.vapid_public_key
    feishuBinding.value = feishuResponse.data.data
    await pushNotifications.refresh(vapidPublicKey.value, prefs.push_endpoints)
    const byType = {}
    for (const pref of prefs.preferences) {
      byType[pref.notification_type] ??= { type: pref.notification_type }
      byType[pref.notification_type][pref.channel] = pref.enabled
    }
    rows.value = Object.values(byType)
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isLoading.value = false
  }
}

const handleFeishuQuery = async () => {
  const status = route.query.feishu
  if (status !== 'bound' && status !== 'error') return
  if (status === 'bound') {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('account.feishu.bindSuccess')
    })
  } else if (route.query.reason === 'already_bound') {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: t('account.feishu.alreadyBound')
    })
  } else {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: t('account.feishu.bindError')
    })
  }
  await router.replace({ path: route.path, query: {} })
}

const browserPushDescription = computed(() => {
  if (!pushNotifications.supported.value) return t('notification.browserPush.unsupported')
  if (pushNotifications.permission.value === 'denied') return t('notification.browserPush.blocked')
  if (!vapidPublicKey.value) return t('notification.browserPush.unavailable')
  return ''
})

const updateBrowserPush = async (value) => {
  if (isUpdatingBrowserPush.value) return

  try {
    isUpdatingBrowserPush.value = true
    if (value) {
      const granted = await pushNotifications.enable(vapidPublicKey.value)
      if (!granted) {
        emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
          variant: 'destructive',
          description: t('notification.browserPush.blocked')
        })
      }
    } else {
      await pushNotifications.disable()
    }
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isUpdatingBrowserPush.value = false
  }
}

const bindFeishu = async () => {
  if (isUpdatingFeishu.value) return
  try {
    isUpdatingFeishu.value = true
    const { data } = await api.getFeishuAuthorizeURL()
    window.location.href = data.data.url
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isUpdatingFeishu.value = false
  }
}

const unbindFeishu = async () => {
  if (isUpdatingFeishu.value) return
  try {
    isUpdatingFeishu.value = true
    unbindDialogOpen.value = false
    await api.unbindFeishu()
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('account.feishu.unbound')
    })
    await fetchPreferences()
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    isUpdatingFeishu.value = false
  }
}

const update = async (row, channel, value) => {
  const key = preferenceKey(row.type, channel)
  if (pendingUpdates.value.has(key)) return

  const previous = row[channel]
  row[channel] = value
  pendingUpdates.value.add(key)
  try {
    await api.updateNotificationPreferences([
      { notification_type: row.type, channel, enabled: value }
    ])
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.savedSuccessfully')
    })
  } catch (error) {
    row[channel] = previous
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  } finally {
    pendingUpdates.value.delete(key)
  }
}

onMounted(async () => {
  await fetchPreferences()
  await handleFeishuQuery()
})
</script>
