// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'

const { copyToClipboard, emitter } = vi.hoisted(() => ({
  copyToClipboard: vi.fn(),
  emitter: { emit: vi.fn() }
}))

vi.mock('@shared-ui/utils/clipboard.js', () => ({ copyToClipboard }))
vi.mock('@main/composables/useEmitter.js', () => ({ useEmitter: () => emitter }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key) => key }) }))
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: {
    props: ['variant', 'size', 'disabled', 'isLoading'],
    setup: (props, { attrs, slots }) => () =>
      h('button', { ...attrs, type: 'button', disabled: props.disabled }, slots.default?.())
  }
}))

import CopyButton from './CopyButton.vue'

let app
let host

const mountButton = async (props = {}) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    render: () => h(CopyButton, { text: 'copy me', ...props })
  })
  app.mount(host)
  await nextTick()
}

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
  vi.clearAllMocks()
})

describe('CopyButton', () => {
  it('forwards disabled to the underlying button and skips copying', async () => {
    await mountButton({ disabled: true })

    const button = host.querySelector('button')
    expect(button.disabled).toBe(true)
    button.click()
    await nextTick()

    expect(copyToClipboard).not.toHaveBeenCalled()
  })

  it('copies the text when enabled', async () => {
    copyToClipboard.mockResolvedValue(true)
    await mountButton()

    const button = host.querySelector('button')
    expect(button.disabled).toBe(false)
    button.click()
    await nextTick()
    await Promise.resolve()

    expect(copyToClipboard).toHaveBeenCalledWith('copy me')
    expect(emitter.emit).toHaveBeenCalled()
  })
})
