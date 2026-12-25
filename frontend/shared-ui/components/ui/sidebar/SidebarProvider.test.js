// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import SidebarProvider from './SidebarProvider.vue'
import { SIDEBAR_COOKIE_NAME, useSidebar } from './utils'

const mocks = vi.hoisted(() => ({
  isMobile: null
}))

vi.mock('@shared-ui/composables', async () => {
  const { ref } = await import('vue')
  mocks.isMobile = ref(false)
  return { useIsMobile: () => mocks.isMobile }
})

const Probe = defineComponent({
  setup() {
    const { state, open, openMobile, toggleSidebar } = useSidebar()
    return () =>
      h('div', [
        h('span', { 'data-test': 'state' }, state.value),
        h('span', { 'data-test': 'open' }, String(open.value)),
        h('span', { 'data-test': 'open-mobile' }, String(openMobile.value)),
        h('button', { type: 'button', 'data-test': 'toggle', onClick: toggleSidebar }, 'toggle')
      ])
  }
})

let app
let root

const mountProviderWithProps = async (getProps) => {
  const emitted = []
  root = document.createElement('div')
  document.body.append(root)
  app = createApp({
    render: () =>
      h(
        SidebarProvider,
        {
          ...getProps(),
          'onUpdate:open': (value) => emitted.push(value)
        },
        { default: () => h(Probe) }
      )
  })
  app.mount(root)
  await nextTick()
  return emitted
}

const mountProvider = (controlledOpen) =>
  mountProviderWithProps(() => ({ open: controlledOpen.value }))
const mountUncontrolledProvider = (defaultOpen) =>
  mountProviderWithProps(() => ({ defaultOpen }))

const text = (selector) => root.querySelector(`[data-test="${selector}"]`).textContent
const toggle = () => root.querySelector('[data-test="toggle"]').click()
const cookieValue = () => {
  const prefix = `${SIDEBAR_COOKIE_NAME}=`
  return document.cookie
    .split('; ')
    .find((entry) => entry.startsWith(prefix))
    ?.slice(prefix.length)
}

beforeEach(() => {
  mocks.isMobile.value = false
  document.cookie = `${SIDEBAR_COOKIE_NAME}=; path=/; max-age=0`
})

afterEach(() => {
  app?.unmount()
  root?.remove()
  app = null
  root = null
})

describe('SidebarProvider controlled open', () => {
  it('drives state from the open prop and emits updates on toggle', async () => {
    const controlledOpen = ref(false)
    const emitted = await mountProvider(controlledOpen)

    expect(text('state')).toBe('collapsed')
    expect(text('open')).toBe('false')

    toggle()
    await nextTick()
    expect(emitted).toEqual([true])
    expect(text('state')).toBe('collapsed')

    controlledOpen.value = true
    await nextTick()
    expect(text('state')).toBe('expanded')
    expect(text('open')).toBe('true')

    toggle()
    await nextTick()
    expect(emitted).toEqual([true, false])
    expect(text('state')).toBe('expanded')
  })

  it('emits alternating values and writes matching cookies for consecutive toggles in one tick', async () => {
    const emitted = await mountProvider(ref(false))

    toggle()
    expect(cookieValue()).toBe('true')
    toggle()
    expect(cookieValue()).toBe('false')
    await nextTick()

    expect(emitted).toEqual([true, false])
    expect(cookieValue()).toBe('false')
    expect(text('state')).toBe('collapsed')
  })

  it('syncs the toggle baseline when the controlled open prop changes externally', async () => {
    const controlledOpen = ref(true)
    const emitted = await mountProvider(controlledOpen)

    controlledOpen.value = false
    await nextTick()
    expect(text('state')).toBe('collapsed')

    toggle()
    await nextTick()
    expect(emitted).toEqual([true])
  })

  it('toggles from the Cmd/Ctrl+B keyboard shortcut', async () => {
    const emitted = await mountProvider(ref(false))

    const metaEvent = new KeyboardEvent('keydown', { key: 'b', metaKey: true, cancelable: true })
    window.dispatchEvent(metaEvent)
    await nextTick()
    expect(metaEvent.defaultPrevented).toBe(true)
    expect(emitted).toEqual([true])

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'b', ctrlKey: true, cancelable: true }))
    await nextTick()
    expect(emitted).toEqual([true, false])
  })

  it('toggles only the mobile drawer without emitting update:open when isMobile', async () => {
    mocks.isMobile.value = true
    const emitted = await mountProvider(ref(true))

    expect(text('open-mobile')).toBe('false')
    toggle()
    await nextTick()
    expect(emitted).toEqual([])
    expect(text('open-mobile')).toBe('true')
    expect(text('state')).toBe('expanded')
    expect(cookieValue()).toBeUndefined()

    toggle()
    await nextTick()
    expect(text('open-mobile')).toBe('false')
  })
})

describe('SidebarProvider uncontrolled open', () => {
  it('starts collapsed when defaultOpen is false and toggles to expanded', async () => {
    const emitted = await mountUncontrolledProvider(false)

    expect(text('state')).toBe('collapsed')
    expect(text('open')).toBe('false')
    expect(cookieValue()).toBeUndefined()

    toggle()
    await nextTick()

    expect(text('state')).toBe('expanded')
    expect(text('open')).toBe('true')
    expect(cookieValue()).toBe('true')
    expect(emitted).toEqual([true])

    toggle()
    await nextTick()

    expect(text('state')).toBe('collapsed')
    expect(text('open')).toBe('false')
    expect(cookieValue()).toBe('false')
    expect(emitted).toEqual([true, false])
  })

  it('starts expanded when defaultOpen is true and toggles to collapsed', async () => {
    const emitted = await mountUncontrolledProvider(true)

    expect(text('state')).toBe('expanded')
    expect(text('open')).toBe('true')

    toggle()
    await nextTick()

    expect(text('state')).toBe('collapsed')
    expect(text('open')).toBe('false')
    expect(cookieValue()).toBe('false')
    expect(emitted).toEqual([false])
  })
})
