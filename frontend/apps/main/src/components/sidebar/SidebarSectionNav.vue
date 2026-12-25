<template>
  <div v-if="section">
    <nav class="flex flex-col gap-1" aria-label="Section navigation">
      <template v-if="section === 'inbox'">
        <template v-if="collapsed">
          <Popover v-if="userStore.teams.length" v-model:open="teamPopoverOpen" :modal="false">
            <PopoverTrigger as-child>
              <button
                type="button"
                class="app-nav-item justify-center px-0"
                :aria-label="t('globals.terms.teamInbox', 2)"
                :title="t('globals.terms.teamInbox', 2)"
                aria-haspopup="dialog"
                :aria-expanded="teamPopoverOpen"
                :aria-current="isTeamInboxActive ? 'page' : undefined"
              >
                <Users class="size-[18px] shrink-0" aria-hidden="true" />
              </button>
            </PopoverTrigger>
            <PopoverContent
              align="start"
              :side-offset="8"
              class="w-64 p-2"
              :aria-label="t('globals.terms.teamInbox', 2)"
            >
              <p class="app-nav-label">{{ t('globals.terms.teamInbox', 2) }}</p>
              <div class="flex flex-col gap-0.5">
                <button
                  v-for="team in userStore.teams"
                  :key="team.id"
                  type="button"
                  class="app-nav-sub"
                  :aria-current="route.params.teamID == team.id ? 'page' : undefined"
                  @click="selectTeam(team.id)"
                >
                  <span v-if="team.emoji" aria-hidden="true">{{ team.emoji }}</span>
                  <span class="min-w-0 flex-1 truncate">{{ team.name }}</span>
                </button>
              </div>
            </PopoverContent>
          </Popover>

          <Popover
            v-if="userStore.can(permissions.VIEW_MANAGE)"
            v-model:open="viewPopoverOpen"
            :modal="false"
          >
            <PopoverTrigger as-child>
              <button
                type="button"
                class="app-nav-item justify-center px-0"
                :aria-label="t('globals.terms.view', 2)"
                :title="t('globals.terms.view', 2)"
                aria-haspopup="dialog"
                :aria-expanded="viewPopoverOpen"
                :aria-current="isViewInboxActive ? 'page' : undefined"
              >
                <Eye class="size-[18px] shrink-0" aria-hidden="true" />
              </button>
            </PopoverTrigger>
            <PopoverContent
              align="start"
              :side-offset="8"
              class="w-64 p-2"
              :aria-label="t('globals.terms.view', 2)"
            >
              <div class="flex items-center justify-between gap-1">
                <p class="app-nav-label">{{ t('globals.terms.view', 2) }}</p>
                <button
                  type="button"
                  class="grid size-6 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-surface-3 hover:text-ink"
                  :aria-label="t('command.newView')"
                  :title="t('command.newView')"
                  @click="createView"
                >
                  <Plus class="size-4" aria-hidden="true" />
                </button>
              </div>
              <div class="flex flex-col gap-0.5">
                <div v-for="view in viewStore.views" :key="view.id" class="group/view relative">
                  <button
                    type="button"
                    class="app-nav-sub pr-8"
                    :aria-current="route.params.viewID == view.id ? 'page' : undefined"
                    @click="selectView(view.id)"
                  >
                    <span class="min-w-0 flex-1 truncate">{{ view.name }}</span>
                    <span
                      v-if="viewSidebarCount(view.id) > 0"
                      class="app-nav-count"
                      :aria-label="t('conversation.sidebarCounts.view', viewSidebarCount(view.id))"
                    >
                      {{ viewSidebarCount(view.id) }}
                    </span>
                  </button>
                  <DropdownMenu>
                    <DropdownMenuTrigger as-child>
                      <button
                        type="button"
                        class="absolute right-1 top-1/2 grid size-6 -translate-y-1/2 place-items-center rounded-md text-muted-foreground opacity-0 hover:bg-surface-3 hover:text-ink focus-visible:opacity-100 group-hover/view:opacity-100"
                        :aria-label="t('globals.messages.moreActions')"
                      >
                        <EllipsisVertical class="size-3.5" aria-hidden="true" />
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start" class="w-40">
                      <DropdownMenuItem @click="editView(view)">
                        {{ t('globals.messages.edit') }}
                      </DropdownMenuItem>
                      <DropdownMenuItem @click="askDeleteView(view)">
                        {{ t('globals.messages.delete') }}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              </div>
            </PopoverContent>
          </Popover>

          <Popover
            v-if="sharedViewStore.sharedViewList.length"
            v-model:open="sharedViewPopoverOpen"
            :modal="false"
          >
            <PopoverTrigger as-child>
              <button
                type="button"
                class="app-nav-item justify-center px-0"
                :aria-label="t('globals.terms.sharedView', 2)"
                :title="t('globals.terms.sharedView', 2)"
                aria-haspopup="dialog"
                :aria-expanded="sharedViewPopoverOpen"
                :aria-current="isSharedViewInboxActive ? 'page' : undefined"
              >
                <Share2 class="size-[18px] shrink-0" aria-hidden="true" />
              </button>
            </PopoverTrigger>
            <PopoverContent
              align="start"
              :side-offset="8"
              class="w-64 p-2"
              :aria-label="t('globals.terms.sharedView', 2)"
            >
              <p class="app-nav-label">{{ t('globals.terms.sharedView', 2) }}</p>
              <div class="flex flex-col gap-0.5">
                <button
                  v-for="view in sharedViewStore.sharedViewList"
                  :key="view.id"
                  type="button"
                  class="app-nav-sub"
                  :aria-current="route.params.viewID == view.id ? 'page' : undefined"
                  @click="selectView(view.id)"
                >
                  <span class="min-w-0 flex-1 truncate">{{ view.name }}</span>
                  <span
                    v-if="viewSidebarCount(view.id) > 0"
                    class="app-nav-count"
                    :aria-label="t('conversation.sidebarCounts.view', viewSidebarCount(view.id))"
                  >
                    {{ viewSidebarCount(view.id) }}
                  </span>
                </button>
              </div>
            </PopoverContent>
          </Popover>
        </template>

        <template v-else>
          <Collapsible v-if="userStore.teams.length" v-model:open="teamInboxOpen">
            <CollapsibleTrigger as-child>
              <button type="button" class="app-nav-item">
                <span
                  class="flex-1 text-left text-xs font-semibold uppercase tracking-wider text-muted-foreground"
                >
                  {{ t('globals.terms.teamInbox', 2) }}
                </span>
                <ChevronRight
                  class="size-4 shrink-0 transition-transform"
                  :class="teamInboxOpen && 'rotate-90'"
                  aria-hidden="true"
                />
              </button>
            </CollapsibleTrigger>
            <CollapsibleContent>
              <div class="flex flex-col gap-0.5 pl-2 pt-0.5">
                <button
                  v-for="team in userStore.teams"
                  :key="team.id"
                  type="button"
                  class="app-nav-sub"
                  :aria-current="route.params.teamID == team.id ? 'page' : undefined"
                  @click="selectTeam(team.id)"
                >
                  <span v-if="team.emoji" aria-hidden="true">{{ team.emoji }}</span>
                  <span class="min-w-0 flex-1 truncate">{{ team.name }}</span>
                </button>
              </div>
            </CollapsibleContent>
          </Collapsible>

          <Collapsible v-if="userStore.can(permissions.VIEW_MANAGE)" v-model:open="viewInboxOpen">
            <CollapsibleTrigger as-child>
              <button type="button" class="app-nav-item">
                <span class="sidebar-section-label flex-1 text-left">
                  {{ t('globals.terms.view', 2) }}
                </span>
                <div>
                  <Plus
                    size="18"
                    class="rounded-md p-1 text-muted-foreground transition-colors hover:bg-surface-3 hover:text-ink"
                    @click.stop="createView"
                  />
                </div>
                <ChevronRight
                  class="size-4 shrink-0 transition-transform"
                  :class="viewInboxOpen && 'rotate-90'"
                  aria-hidden="true"
                />
              </button>
            </CollapsibleTrigger>
            <CollapsibleContent>
              <div class="flex flex-col gap-0.5 pl-2 pt-0.5">
                <div v-for="view in viewStore.views" :key="view.id" class="group/view relative">
                  <button
                    type="button"
                    class="app-nav-sub pr-8"
                    :aria-current="route.params.viewID == view.id ? 'page' : undefined"
                    @click="selectView(view.id)"
                  >
                    <span class="min-w-0 flex-1 truncate">{{ view.name }}</span>
                    <span
                      v-if="viewSidebarCount(view.id) > 0"
                      class="app-nav-count"
                      :aria-label="t('conversation.sidebarCounts.view', viewSidebarCount(view.id))"
                    >
                      {{ viewSidebarCount(view.id) }}
                    </span>
                  </button>
                  <DropdownMenu>
                    <DropdownMenuTrigger as-child>
                      <button
                        type="button"
                        class="absolute right-1 top-1/2 grid size-6 -translate-y-1/2 place-items-center rounded-md text-muted-foreground opacity-0 hover:bg-surface-3 hover:text-ink focus-visible:opacity-100 group-hover/view:opacity-100"
                        :aria-label="t('globals.messages.moreActions')"
                      >
                        <EllipsisVertical class="size-3.5" aria-hidden="true" />
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start" class="w-40">
                      <DropdownMenuItem @click="editView(view)">
                        {{ t('globals.messages.edit') }}
                      </DropdownMenuItem>
                      <DropdownMenuItem @click="askDeleteView(view)">
                        {{ t('globals.messages.delete') }}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              </div>
            </CollapsibleContent>
          </Collapsible>

          <Collapsible
            v-if="sharedViewStore.sharedViewList.length"
            v-model:open="sharedViewInboxOpen"
          >
            <CollapsibleTrigger as-child>
              <button type="button" class="app-nav-item">
                <span
                  class="flex-1 text-left text-xs font-semibold uppercase tracking-wider text-muted-foreground"
                >
                  {{ t('globals.terms.sharedView', 2) }}
                </span>
                <ChevronRight
                  class="size-4 shrink-0 transition-transform"
                  :class="sharedViewInboxOpen && 'rotate-90'"
                  aria-hidden="true"
                />
              </button>
            </CollapsibleTrigger>
            <CollapsibleContent>
              <div class="flex flex-col gap-0.5 pl-2 pt-0.5">
                <button
                  v-for="view in sharedViewStore.sharedViewList"
                  :key="view.id"
                  type="button"
                  class="app-nav-sub"
                  :aria-current="route.params.viewID == view.id ? 'page' : undefined"
                  @click="selectView(view.id)"
                >
                  <span class="min-w-0 flex-1 truncate">{{ view.name }}</span>
                  <span
                    v-if="viewSidebarCount(view.id) > 0"
                    class="app-nav-count"
                    :aria-label="t('conversation.sidebarCounts.view', viewSidebarCount(view.id))"
                  >
                    {{ viewSidebarCount(view.id) }}
                  </span>
                </button>
              </div>
            </CollapsibleContent>
          </Collapsible>
        </template>
      </template>

      <template v-else-if="section === 'admin'">
        <div v-for="item in filteredAdminNavItems" :key="item.titleKey">
          <Collapsible
            :open="openAdminGroup === item.titleKey"
            @update:open="setAdminGroup(item.titleKey, $event)"
          >
            <CollapsibleTrigger as-child>
              <button type="button" class="app-nav-item">
                <span class="min-w-0 flex-1 truncate text-left">
                  {{ t(item.titleKey, item.isTitleKeyPlural ? 2 : 1) }}
                </span>
                <BetaBadge v-if="item.badge">{{ item.badge }}</BetaBadge>
                <ChevronRight
                  class="size-4 shrink-0 transition-transform"
                  :class="openAdminGroup === item.titleKey && 'rotate-90'"
                  aria-hidden="true"
                />
              </button>
            </CollapsibleTrigger>
            <CollapsibleContent>
              <div class="flex flex-col gap-0.5 pl-2 pt-0.5">
                <router-link
                  v-for="child in item.children"
                  :key="child.titleKey"
                  :to="child.href"
                  class="app-nav-sub"
                  :aria-current="isPathActive(child.href) ? 'page' : undefined"
                >
                  <component
                    :is="navIconMap[child.icon]"
                    v-if="child.icon"
                    class="size-3.5 shrink-0"
                    aria-hidden="true"
                  />
                  <span class="truncate">
                    {{ t(child.titleKey, child.isTitleKeyPlural ? 2 : 1) }}
                  </span>
                </router-link>
              </div>
            </CollapsibleContent>
          </Collapsible>
        </div>
      </template>

      <template v-else-if="section === 'account'">
        <p v-if="!collapsed" class="app-nav-label">{{ t('globals.terms.account') }}</p>
        <router-link
          v-for="item in accountItems"
          :key="item.titleKey"
          :to="item.href"
          class="app-nav-item"
          :class="collapsed && 'justify-center px-0'"
          :aria-current="isPathActive(item.href) ? 'page' : undefined"
          :aria-label="collapsed ? accountItemLabel(item) : undefined"
          :title="collapsed ? accountItemLabel(item) : undefined"
        >
          <component
            :is="navIconMap[item.icon]"
            v-if="item.icon"
            class="size-[18px] shrink-0"
            aria-hidden="true"
          />
          <span v-if="!collapsed" class="truncate">
            {{ accountItemLabel(item) }}
          </span>
        </router-link>
      </template>
    </nav>

    <AlertDialog v-model:open="deleteDialogOpen">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ t('globals.messages.areYouAbsolutelySure') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ t('confirm.deleteView') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ t('globals.messages.cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" @click="deleteView">
            {{ t('globals.messages.delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import { ChevronRight, EllipsisVertical, Eye, Plus, Share2, Users } from 'lucide-vue-next'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger
} from '@shared-ui/components/ui/collapsible'
import { Popover, PopoverContent, PopoverTrigger } from '@shared-ui/components/ui/popover'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@shared-ui/components/ui/dropdown-menu'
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
import { useSidebar } from '@shared-ui/components/ui/sidebar'
import BetaBadge from '@main/components/BetaBadge.vue'
import { navIconMap } from '@main/constants/navIcons'
import { permissions } from '@main/constants/permissions'
import {
  accountNavItems,
  adminNavItems,
  isAccountPath,
  isPortalAccountPath,
  portalAccountNavItems
} from '@main/constants/navigation'
import { filterNavItems } from '@main/utils/nav-permissions'
import { useInboxNavigation } from '@main/composables/useInboxNavigation'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents'
import { useUserStore } from '@main/stores/user'
import { useViewStore } from '@main/stores/view'
import { useSharedViewStore } from '@main/stores/sharedView'
import { useConversationStore } from '@main/stores/conversation'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'

const props = defineProps({
  forceSection: { type: String, default: '' },
  // Inbox and account render icon triggers while collapsed; admin keeps its full list.
  collapsed: { type: Boolean, default: false }
})

const route = useRoute()
const { t } = useI18n()
const emitter = useEmitter()
const { isMobile, setOpenMobile } = useSidebar()
const userStore = useUserStore()
const viewStore = useViewStore()
const sharedViewStore = useSharedViewStore()
const conversationStore = useConversationStore()
const { navigateToTeamInbox, navigateToViewInbox } = useInboxNavigation()

const teamInboxOpen = useStorage('teamInboxOpen', true)
const viewInboxOpen = useStorage('viewInboxOpen', true)
const sharedViewInboxOpen = useStorage('sharedViewInboxOpen', true)

const teamPopoverOpen = ref(false)
const viewPopoverOpen = ref(false)
const sharedViewPopoverOpen = ref(false)

const deleteDialogOpen = ref(false)
const viewToDelete = ref(null)
const openAdminGroup = ref(null)

const hasInboxExtras = computed(() =>
  userStore.teams.length > 0 ||
  userStore.can(permissions.VIEW_MANAGE) ||
  sharedViewStore.sharedViewList.length > 0
)

const isTeamInboxActive = computed(() =>
  userStore.teams.some((team) => route.params.teamID == team.id)
)
const isViewInboxActive = computed(() =>
  viewStore.views.some((view) => route.params.viewID == view.id)
)
const isSharedViewInboxActive = computed(() =>
  sharedViewStore.sharedViewList.some((view) => route.params.viewID == view.id)
)

const section = computed(() => {
  if (props.forceSection) return props.forceSection
  if (route.path.startsWith('/inboxes')) return hasInboxExtras.value ? 'inbox' : null
  // Contacts has a single view; the primary nav item is the only entry.
  if (route.path.startsWith('/contacts')) return null
  // Settings navigation lives in the settings page's own column, not the app sidebar.
  if (route.path.startsWith('/admin')) return null
  // Reports has a single view; the primary nav item is the only entry.
  if (route.path.startsWith('/reports')) return null
  if (isAccountPath(route.path)) return 'account'
  return null
})

const accountItems = computed(() =>
  isPortalAccountPath(route.path) ? portalAccountNavItems : accountNavItems
)
const accountItemLabel = (item) => t(item.titleKey, item.isTitleKeyPlural ? 2 : 1)
const filteredAdminNavItems = computed(() => filterNavItems(adminNavItems, userStore.can))

const isPathActive = (href) => route.path === href || route.path.startsWith(`${href}/`)
const viewSidebarCount = (viewID) => conversationStore.sidebarCounts.views?.[viewID] ?? 0
const closeMobile = () => {
  if (isMobile.value) setOpenMobile(false)
}
const closePopovers = () => {
  teamPopoverOpen.value = false
  viewPopoverOpen.value = false
  sharedViewPopoverOpen.value = false
}
watch([() => props.collapsed, section], closePopovers)
watch(() => route.fullPath, closePopovers)

const selectTeam = (teamID) => {
  navigateToTeamInbox(teamID)
  closePopovers()
  closeMobile()
}

const selectView = (viewID) => {
  navigateToViewInbox(viewID)
  closePopovers()
  closeMobile()
}

const createView = () => {
  emitter.emit(EMITTER_EVENTS.OPEN_VIEW_FORM)
  closePopovers()
  closeMobile()
}

const editView = (view) => {
  emitter.emit(EMITTER_EVENTS.OPEN_VIEW_FORM, view)
  closePopovers()
  closeMobile()
}

const askDeleteView = (view) => {
  viewToDelete.value = view
  deleteDialogOpen.value = true
  closePopovers()
}

const deleteView = async () => {
  try {
    await api.deleteView(viewToDelete.value.id)
    emitter.emit(EMITTER_EVENTS.REFRESH_LIST, { model: 'view' })
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      description: t('globals.messages.deletedSuccessfully')
    })
  } catch (err) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(err).message
    })
  }
  deleteDialogOpen.value = false
  viewToDelete.value = null
}

const setAdminGroup = (titleKey, open) => {
  openAdminGroup.value = open ? titleKey : null
}

watch(
  [() => route.path, filteredAdminNavItems],
  () => {
    const active = filteredAdminNavItems.value.find((item) =>
      item.children?.some((child) => isPathActive(child.href))
    )
    if (active) openAdminGroup.value = active.titleKey
  },
  { immediate: true }
)
</script>
