<template>
  <div class="h-full">
    <div class="flex max-w-2xl flex-col space-y-5 rounded-xl border border-border bg-card p-5">
      <div class="space-y-1">
        <h2 class="text-base font-semibold text-foreground">
          {{ $t('account.preferences.theme') }}
        </h2>
        <p class="text-xs text-muted-foreground">{{ $t('account.preferences.themeHelp') }}</p>
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2" role="group" :aria-label="$t('account.preferences.theme')">
        <button
          v-for="theme in themes"
          :key="theme.id"
          type="button"
          :aria-pressed="theme.id === selectedThemeId"
          :aria-label="`${theme.primary} / ${theme.accent}`"
          class="flex items-center gap-3 rounded-lg border p-3 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="
            theme.id === selectedThemeId
              ? 'border-primary ring-1 ring-primary'
              : 'border-border can-hover:hover:border-primary-border'
          "
          @click="selectedThemeId = theme.id"
        >
          <span
            class="flex size-9 shrink-0 overflow-hidden rounded-full border border-border"
            aria-hidden="true"
          >
            <span class="w-1/2" :style="{ backgroundColor: theme.primary }" />
            <span class="w-1/2" :style="{ backgroundColor: theme.accent }" />
          </span>
          <span class="flex min-w-0 flex-1 flex-col">
            <span class="truncate text-xs font-medium text-foreground">{{ theme.primary }}</span>
            <span class="truncate text-[11px] text-muted-foreground">{{ theme.accent }}</span>
          </span>
          <span
            v-if="theme.id === DEFAULT_COLOR_THEME_ID"
            class="shrink-0 rounded-full bg-surface-2 px-2 py-0.5 text-[11px] text-muted-foreground"
          >
            {{ $t('account.preferences.default') }}
          </span>
          <Check v-if="theme.id === selectedThemeId" class="size-4 shrink-0 text-primary" aria-hidden="true" />
        </button>
      </div>

      <div v-if="!isPortal" class="space-y-3 border-t border-border pt-5">
        <h2 class="text-base font-semibold text-foreground">
          {{ $t('account.preferences.replies') }}
        </h2>
        <label class="flex cursor-pointer items-start gap-3">
          <Checkbox
            class="mt-0.5"
            :checked="draftPrivateNoteByDefault"
            @update:checked="(value) => (draftPrivateNoteByDefault = value)"
          />
          <span class="min-w-0 space-y-1">
            <span class="block text-sm text-foreground">
              {{ $t('account.preferences.privateNoteByDefault') }}
            </span>
            <span class="block text-xs text-muted-foreground">
              {{ $t('account.preferences.privateNoteByDefaultHelp') }}
            </span>
          </span>
        </label>
      </div>

      <div class="flex justify-end border-t border-border pt-5">
        <Button type="button" @click="savePreferences">
          {{ $t('globals.messages.save') }}
        </Button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check } from 'lucide-vue-next'
import { Button } from '@shared-ui/components/ui/button'
import { Checkbox } from '@shared-ui/components/ui/checkbox'
import { DEFAULT_COLOR_THEME_ID } from '@shared-ui/constants/colorThemes.js'
import { useColorTheme } from '@shared-ui/composables/useColorTheme.js'
import { useReplyPreferences } from '@main/composables/useReplyPreferences'
import { usePortalStore } from '@main/stores/portal'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'

defineOptions({ name: 'AccountPreferences' })

const { t } = useI18n()
const emitter = useEmitter()
const portalStore = usePortalStore()
const isPortal = computed(() => portalStore.isContact)
const { themes, themeId, setTheme } = useColorTheme()
const { privateNoteByDefault, setPrivateNoteByDefault } = useReplyPreferences()

// Edits stay local until Save so the page behaves like the other settings forms.
const selectedThemeId = ref(themeId.value)
const draftPrivateNoteByDefault = ref(privateNoteByDefault.value)

const savePreferences = () => {
  setTheme(selectedThemeId.value)
  if (!isPortal.value) setPrivateNoteByDefault(draftPrivateNoteByDefault.value)
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
    description: t('globals.messages.savedSuccessfully')
  })
}
</script>
