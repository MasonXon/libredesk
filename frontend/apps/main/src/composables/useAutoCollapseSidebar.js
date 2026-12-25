import { computed, ref, watch } from 'vue'
import { useMediaQuery, useStorage } from '@vueuse/core'

// Tailwind lg up to the last fractional pixel before xl: 1024 starts desktop, 1280 starts xl.
export const SIDEBAR_AUTO_COLLAPSE_QUERY = '(min-width: 1024px) and (max-width: 1279.98px)'
export const SIDEBAR_STORAGE_KEY = 'mainSidebarOpen'

export function useAutoCollapseSidebar () {
  const sidebarOpen = useStorage(SIDEBAR_STORAGE_KEY, false)
  const isMedium = useMediaQuery(SIDEBAR_AUTO_COLLAPSE_QUERY)
  // Scoped to the current medium-width session; never persisted or allowed to override the wide preference.
  const mediumOverride = ref(null)

  // Clear the manual override on any breakpoint crossing; sync keeps it in the same tick as the media change.
  watch(isMedium, () => { mediumOverride.value = null }, { flush: 'sync' })

  const open = computed(() => (isMedium.value ? mediumOverride.value ?? false : sidebarOpen.value))

  const setOpen = (value) => {
    if (isMedium.value) {
      mediumOverride.value = value
      return
    }
    sidebarOpen.value = value
  }

  return { open, setOpen }
}
