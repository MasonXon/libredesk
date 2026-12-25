// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  missingWarn: false,
  fallbackWarn: false,
  messages: { 'en-US': {} }
})

vi.mock('@shared-ui/components/ui/dialog', () => {
  const wrapper = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Dialog: {
      props: ['open'],
      setup: (props, { slots }) =>
        () => h('div', { 'data-open': String(props.open) }, slots.default?.())
    },
    DialogContent: wrapper(),
    DialogDescription: wrapper('p'),
    DialogFooter: wrapper(),
    DialogHeader: wrapper(),
    DialogTitle: wrapper('h2')
  }
})
vi.mock('@shared-ui/components/ui/button', () => ({
  Button: {
    setup: (_, { slots, attrs }) => () => h('button', attrs, slots.default?.())
  }
}))
vi.mock('@shared-ui/components/ui/input', () => ({
  Input: {
    props: ['modelValue'],
    setup: (props, { attrs }) => () =>
      h('input', { ...attrs, value: props.modelValue ?? '' })
  }
}))
vi.mock('@shared-ui/components/ui/label', () => ({
  Label: {
    setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
  }
}))
vi.mock('@/components/button/CopyButton.vue', () => ({
  default: {
    props: ['text', 'variant', 'size', 'showText', 'disabled'],
    setup: (props, { attrs }) => () =>
      h('button', {
        ...attrs,
        type: 'button',
        'data-testid': 'copy-button',
        'data-text': props.text,
        disabled: props.disabled
      })
  }
}))

import WebhookSetupDialog from './WebhookSetupDialog.vue'

let app
let host

const settle = async () => {
  for (let i = 0; i < 6; i++) await nextTick()
}

const mountDialog = async (props = {}) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    render: () =>
      h(WebhookSetupDialog, {
        open: true,
        provider: 'scion',
        webhookUrl: 'https://desk.example.com/webhooks/integrations/scion/7',
        webhookSecret: 'a'.repeat(32),
        ...props,
        onDone: props.onDone ?? vi.fn()
      })
  })
  app.use(i18n)
  app.mount(host)
  await settle()
}

beforeEach(() => {
  vi.clearAllMocks()
})

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('WebhookSetupDialog', () => {
  it.each(['scion', 'github', 'gitlab'])(
    'shows the read-only webhook URL and secret for %s',
    async (provider) => {
      const onDone = vi.fn()
      await mountDialog({ provider, onDone })

      const inputs = [...host.querySelectorAll('input[readonly]')]
      expect(inputs).toHaveLength(2)
      expect(inputs[0].value).toBe(
        'https://desk.example.com/webhooks/integrations/scion/7'
      )
      expect(inputs[1].value).toBe('\u2022'.repeat(16))
      expect(inputs[1].value).not.toBe('a'.repeat(32))
      expect(inputs[1].type).toBe('password')
      expect(inputs.every((input) => input.classList.contains('bg-muted'))).toBe(true)
      expect(
        inputs.every((input) => input.classList.contains('text-muted-foreground'))
      ).toBe(true)
      expect(inputs.every((input) => input.classList.contains('cursor-default'))).toBe(true)
      const labels = [...host.querySelectorAll('label')]
      expect(labels.map((label) => label.getAttribute('for'))).toEqual(
        inputs.map((input) => input.id)
      )
      expect(labels.map((label) => label.textContent)).toEqual([
        'admin.integrations.webhookUrl',
        'admin.integrations.webhookSecret'
      ])
      const copyButtons = [...host.querySelectorAll('[data-testid="copy-button"]')]
      expect(copyButtons.map((button) => button.dataset.text)).toEqual([
        'https://desk.example.com/webhooks/integrations/scion/7',
        'a'.repeat(32)
      ])
      expect(copyButtons.every((button) => !button.disabled)).toBe(true)
      expect(host.textContent).toContain('admin.integrations.webhookSecret')
      expect(host.textContent).toContain(`admin.integrations.webhookInstructions.${provider}`)
      expect(host.textContent).not.toContain('admin.integrations.webhookSetup.scionSecretHint')
      expect(host.textContent).not.toContain('admin.integrations.webhookSetup.scionDone')

      const doneButton = [...host.querySelectorAll('button')].find((button) =>
        button.textContent.includes('admin.integrations.webhookSetup.done')
      )
      doneButton.click()
      await settle()
      expect(onDone).toHaveBeenCalled()
    }
  )

  it('disables the copy buttons when the webhook values are empty', async () => {
    await mountDialog({ webhookUrl: '', webhookSecret: '' })

    const copyButtons = [...host.querySelectorAll('[data-testid="copy-button"]')]
    expect(copyButtons).toHaveLength(2)
    expect(copyButtons.every((button) => button.disabled)).toBe(true)
  })
})
