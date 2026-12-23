<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageTitleBar v-if="title" :title="title" :description="description" />
    <div class="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden px-2.5 pb-2.5 lg:flex-row">
      <aside
        class="settings-nav admin-settings-nav flex max-h-[38vh] shrink-0 flex-col overflow-hidden rounded-xl border border-border bg-card lg:max-h-none lg:w-[345px]"
        :aria-label="$t('admin.general.sections')"
      >
        <div class="shrink-0 border-b border-border px-3.5 py-2.5">
          <h2 class="text-[15px] font-semibold tracking-[-0.01em]">
            {{ $t('admin.general.sections') }}
          </h2>
        </div>
        <div class="min-h-0 flex-1 overflow-y-auto">
          <SidebarSectionNav force-section="admin" />
        </div>
      </aside>

      <div
        class="admin-scroll min-h-0 min-w-0 flex-1 overscroll-contain"
        :class="
          !isGeneralSettingsRoute && $route.name !== 'admin'
            ? 'overflow-hidden'
            : 'overflow-y-auto'
        "
      >
        <div class="admin-content h-full min-h-full">
          <div class="flex h-full min-h-0 flex-col">
            <div
              v-if="$route.name === 'admin'"
              class="flex min-h-32 flex-grow items-center justify-center px-6"
            >
              <p class="text-sm text-muted-foreground">{{ $t('admin.empty') }}</p>
            </div>
            <div v-else-if="isGeneralSettingsRoute" class="flex flex-grow flex-col">
              <router-view />
            </div>
            <div
              v-else
              class="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border border-border bg-card"
            >
              <div
                class="admin-detail-scroll min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4"
              >
                <router-view />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PageTitleBar from '@main/components/layout/PageTitleBar.vue'
import SidebarSectionNav from '@main/components/sidebar/SidebarSectionNav.vue'

const route = useRoute()
const { t } = useI18n()

const isGeneralSettingsRoute = computed(() => route.name === 'general')

const title = computed(() => {
  const key = route.meta?.titleKey
  if (!key) return ''
  return t(key, route.meta?.titleCount || 1)
})

const description = computed(() => (route.meta?.descriptionKey ? t(route.meta.descriptionKey) : ''))
</script>

<style scoped>
.admin-scroll:not(.overflow-hidden) {
  scrollbar-gutter: stable;
  padding-right: 4px;
}

.admin-detail-scroll {
  scrollbar-gutter: stable;
}

.admin-content {
  container-type: inline-size;
}

/* Settings sections use a flat selection bar, matching the approved design. */
.admin-settings-nav :deep(.app-nav-item[aria-current='page']),
.admin-settings-nav :deep(.app-nav-sub[aria-current='page']) {
  border-radius: 0;
}
</style>
