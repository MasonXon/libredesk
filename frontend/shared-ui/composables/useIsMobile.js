import { useMediaQuery } from '@vueuse/core'

// 1023.98px covers fractional viewports below Tailwind's `lg:` (min-width: 1024px).
export function useIsMobile() {
  return useMediaQuery('(max-width: 1023.98px)')
}
