// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, defineComponent, h, nextTick } from 'vue'
import { provideSSRWidth } from '@vueuse/core'
import { useIsMobile } from '@shared-ui/composables'
import { useAutoCollapseSidebar } from './useAutoCollapseSidebar'

let app
let root

const mountAtWidth = async (width) => {
  let isMobile
  let open
  const Probe = defineComponent({
    setup() {
      isMobile = useIsMobile()
      ;({ open } = useAutoCollapseSidebar())
      return () => h('div')
    }
  })
  root = document.createElement('div')
  app = createApp(Probe)
  provideSSRWidth(width, app)
  app.mount(root)
  await nextTick()
  return { isMobile: isMobile.value, open: open.value }
}

afterEach(() => {
  app?.unmount()
  root?.remove()
  app = null
  root = null
  localStorage.removeItem('mainSidebarOpen')
})

describe('sidebar breakpoint boundaries', () => {
  it('treats 1023.5px as mobile and not medium', async () => {
    localStorage.setItem('mainSidebarOpen', 'true')

    expect(await mountAtWidth(1023.5)).toEqual({ isMobile: true, open: true })
  })

  it('treats 1024px as medium', async () => {
    localStorage.setItem('mainSidebarOpen', 'true')

    expect(await mountAtWidth(1024)).toEqual({ isMobile: false, open: false })
  })

  it('treats 1279.5px as medium', async () => {
    localStorage.setItem('mainSidebarOpen', 'true')

    expect(await mountAtWidth(1279.5)).toEqual({ isMobile: false, open: false })
  })

  it('treats 1280px as wide', async () => {
    localStorage.setItem('mainSidebarOpen', 'true')

    expect(await mountAtWidth(1280)).toEqual({ isMobile: false, open: true })
  })
})
