// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const { api, emitter } = vi.hoisted(() => ({
  api: {
    getRoles: vi.fn(),
    createSSOAccessAllowedDomain: vi.fn(),
    updateSSOAccessAllowedDomain: vi.fn(),
    deleteSSOAccessAllowedDomain: vi.fn()
  },
  emitter: { emit: vi.fn() }
}))

vi.mock('@/api', () => ({ default: api }))
vi.mock('@/composables/useEmitter', () => ({ useEmitter: () => emitter }))
vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error.message })
}))
vi.mock('@tanstack/vue-virtual', async () => {
  const { computed } = await import('vue')
  return {
    useVirtualizer: vi.fn((options) =>
      computed(() => ({
        getVirtualItems: () =>
          Array.from({ length: options.count }, (_, index) => ({
            index,
            start: index * 52,
            end: (index + 1) * 52
          })),
        getTotalSize: () => options.count * 52,
        measureElement: vi.fn()
      }))
    )
  }
})
vi.mock('@shared-ui/components/ui/alert-dialog', async () => {
  const { h, inject, provide } = await import('vue')
  const passThrough = (tag = 'div') => ({
    setup:
      (_, { slots, attrs }) =>
      () =>
        h(tag, attrs, slots.default?.())
  })
  const alertDialogKey = Symbol('alert-dialog')
  // radix-vue renders both footer buttons as DialogClose, so a click closes the dialog
  // before the consumer's own click handler runs.
  const dialogCloseButton = (marker) => ({
    inheritAttrs: false,
    setup(_, { slots, attrs }) {
      const dialog = inject(alertDialogKey)
      return () =>
        h(
          'button',
          {
            ...attrs,
            type: 'button',
            [marker]: 'true',
            onClick: () => {
              dialog.close()
              attrs.onClick?.()
            }
          },
          slots.default?.()
        )
    }
  })
  return {
    AlertDialog: {
      props: { open: { type: Boolean, default: false } },
      emits: ['update:open'],
      setup(props, { slots, attrs, emit }) {
        provide(alertDialogKey, { close: () => emit('update:open', false) })
        return () => (props.open ? h('div', attrs, slots.default?.()) : null)
      }
    },
    AlertDialogContent: passThrough(),
    AlertDialogDescription: passThrough('p'),
    AlertDialogFooter: passThrough(),
    AlertDialogHeader: passThrough(),
    AlertDialogTitle: passThrough('h2'),
    AlertDialogCancel: dialogCloseButton('data-alert-cancel'),
    AlertDialogAction: dialogCloseButton('data-alert-action')
  }
})
vi.mock('@shared-ui/components/ui/select', async () => {
  const { h, inject, provide, reactive } = await import('vue')
  const selectKey = Symbol('select')
  return {
    Select: {
      props: { modelValue: { type: [String, Number], default: undefined } },
      emits: ['update:modelValue'],
      setup(props, { slots, emit }) {
        provide(selectKey, { props, emit, triggerAttrs: reactive({}) })
        return () => h('div', { 'data-select-root': 'true' }, slots.default?.())
      }
    },
    SelectTrigger: {
      setup(_, { slots, attrs }) {
        const select = inject(selectKey)
        Object.assign(select.triggerAttrs, attrs)
        return () => h('div', { 'data-select-trigger': 'true' }, slots.default?.())
      }
    },
    SelectValue: {
      setup(_, { slots }) {
        return () => h('span', { 'data-select-value': 'true' }, slots.default?.())
      }
    },
    SelectContent: {
      setup(_, { slots }) {
        const select = inject(selectKey)
        return () =>
          h(
            'select',
            {
              ...select.triggerAttrs,
              value: select.props.modelValue,
              onChange: (event) => select.emit('update:modelValue', event.target.value)
            },
            slots.default?.()
          )
      }
    },
    SelectGroup: {
      setup(_, { slots }) {
        return () => slots.default?.()
      }
    },
    SelectItem: {
      props: { value: { required: true } },
      setup(props, { slots }) {
        const select = inject(selectKey)
        return () =>
          h(
            'option',
            {
              value: props.value,
              selected: String(select.props.modelValue ?? '') === String(props.value)
            },
            slots.default?.()
          )
      }
    }
  }
})

import AllowedDomains from './AllowedDomains.vue'

const translations = {
  'globals.terms.loading': 'Loading',
  'globals.terms.createdAt': 'Created at',
  'globals.messages.noResultsFound': 'No results found',
  'globals.messages.cancel': 'Cancel',
  'ssoAccess.whitelistDescription': 'Allow exact verified domains.',
  'ssoAccess.domain': 'Domain',
  'ssoAccess.agentRole': 'Agent role',
  'ssoAccess.defaultAgentRole': 'Default (Agent)',
  'ssoAccess.agentRoleHint':
    'Agents auto-provisioned from this domain get this role. Customer portal contacts are not affected.',
  'ssoAccess.requireEmailVerified': 'Verify email',
  'ssoAccess.domainUpdated': 'Domain updated.',
  'ssoAccess.domainPlaceholder': 'example.com',
  'ssoAccess.addDomain': 'Add domain',
  'ssoAccess.domainAdded': 'Domain added.',
  'ssoAccess.domainDeleted': 'Domain deleted.',
  'ssoAccess.deleteDomain': 'Delete domain',
  'ssoAccess.deleteDomainConfirm': 'Delete this domain?',
  'ssoAccess.whitelistEmpty': 'No domains whitelisted.',
  'ssoAccess.invalidRole': 'Role not found.',
  'ssoAccess.adminRoleNotAllowed': "The built-in Admin role can't be assigned automatically from a whitelist domain.",
  'ssoAccess.requestedAt': 'Requested'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

let app
let host
let onChanged

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountDomains = async (domains = []) => {
  onChanged = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(AllowedDomains, { domains, loading: false, onChanged })
  app.use(i18n)
  app.mount(host)
  await settle()
}

const buttonByText = (root, text) =>
  [...root.querySelectorAll('button')].find((button) => button.textContent.trim() === text)

beforeEach(() => {
  vi.clearAllMocks()
  api.getRoles.mockResolvedValue({
    data: {
      data: [
        { id: 1, name: 'Agent' },
        { id: 7, name: '客服' },
        { id: 2, name: 'Admin' }
      ]
    }
  })
  api.createSSOAccessAllowedDomain.mockResolvedValue({})
  api.updateSSOAccessAllowedDomain.mockResolvedValue({})
  api.deleteSSOAccessAllowedDomain.mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
  onChanged = undefined
})

describe('SSO allowed domains', () => {
  it('lists domains and submits a trimmed domain', async () => {
    await mountDomains([{ id: 1, domain: 'example.com', created_at: '2026-12-16T08:00:00Z' }])

    expect(host.textContent).toContain('Allow exact verified domains.')
    expect(host.querySelector('tbody').textContent).toContain('example.com')

    const input = host.querySelector('input')
    input.value = '  sub.example.com  '
    input.dispatchEvent(new Event('input'))
    await nextTick()
    host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(api.createSSOAccessAllowedDomain).toHaveBeenCalledWith('sub.example.com', true, null)
    expect(input.value).toBe('')
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Domain added.'
    })
  })

  it('renders controlled checkboxes and toggles require_email_verified', async () => {
    await mountDomains([
      { id: 1, domain: 'example.com', require_email_verified: true, created_at: '2026-12-16T08:00:00Z' },
      { id: 2, domain: 'other.com', require_email_verified: false, created_at: '2026-12-16T08:00:00Z' }
    ])

    const rowCheckboxes = [...host.querySelectorAll('tbody [role="checkbox"]')]
    expect(rowCheckboxes.map((checkbox) => checkbox.getAttribute('data-state'))).toEqual(['checked', 'unchecked'])
    expect(rowCheckboxes[0].getAttribute('aria-label')).toContain('example.com')

    rowCheckboxes[0].click()
    await settle()
    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(1, false, null)
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Domain updated.'
    })
  })

  it('shows an error toast and refreshes when updating require_email_verified fails', async () => {
    api.updateSSOAccessAllowedDomain.mockRejectedValue({ message: 'Update failed.' })
    await mountDomains([
      { id: 1, domain: 'example.com', require_email_verified: false, created_at: '2026-12-16T08:00:00Z' }
    ])

    host.querySelector('tbody [role="checkbox"]').click()
    await settle()

    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(1, true, null)
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'Update failed.'
    })
  })

  it('disables submission for empty input', async () => {
    await mountDomains()

    const add = buttonByText(host, 'Add domain')
    expect(add.disabled).toBe(true)

    const input = host.querySelector('input')
    input.value = 'example.com'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    expect(add.disabled).toBe(false)
  })

  it('shows the backend error when adding a domain fails', async () => {
    api.createSSOAccessAllowedDomain.mockRejectedValue({
      message: 'This domain is already whitelisted.'
    })
    await mountDomains()

    const input = host.querySelector('input')
    input.value = 'example.com'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(onChanged).not.toHaveBeenCalled()
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'This domain is already whitelisted.'
    })
  })

  it('deletes a domain after confirmation', async () => {
    await mountDomains([{ id: 5, domain: 'example.com', created_at: '2026-12-16T08:00:00Z' }])

    buttonByText(host.querySelector('tbody'), 'Delete domain').click()
    await nextTick()
    expect(host.textContent).toContain('Delete this domain?')

    host.querySelector('[data-alert-action]').click()
    await settle()

    expect(api.deleteSSOAccessAllowedDomain).toHaveBeenCalledWith(5)
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Domain deleted.'
    })
    expect(host.querySelector('[data-alert-action]')).toBeNull()
  })

  it('shows a destructive toast and keeps the list when deleting fails', async () => {
    api.deleteSSOAccessAllowedDomain.mockRejectedValue({ message: 'Domain in use.' })
    await mountDomains([{ id: 5, domain: 'example.com', created_at: '2026-12-16T08:00:00Z' }])

    buttonByText(host.querySelector('tbody'), 'Delete domain').click()
    await nextTick()
    host.querySelector('[data-alert-action]').click()
    await settle()

    expect(onChanged).not.toHaveBeenCalled()
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'Domain in use.'
    })
    expect(host.querySelector('[data-alert-action]')).toBeNull()

    // the in-flight flag must be released so a later confirmation can still submit
    buttonByText(host.querySelector('tbody'), 'Delete domain').click()
    await nextTick()
    expect(host.querySelector('[data-alert-action]').disabled).toBe(false)

    host.querySelector('[data-alert-action]').click()
    await settle()
    expect(api.deleteSSOAccessAllowedDomain).toHaveBeenCalledTimes(2)
  })

  it('does not delete when the confirmation is cancelled', async () => {
    await mountDomains([{ id: 5, domain: 'example.com', created_at: '2026-12-16T08:00:00Z' }])

    buttonByText(host.querySelector('tbody'), 'Delete domain').click()
    await nextTick()
    host.querySelector('[data-alert-cancel]').click()
    await settle()

    expect(api.deleteSSOAccessAllowedDomain).not.toHaveBeenCalled()
    expect(onChanged).not.toHaveBeenCalled()
    expect(host.querySelector('[data-alert-action]')).toBeNull()
  })

  it('deletes each row after reopening the dialog', async () => {
    await mountDomains([
      { id: 5, domain: 'example.com', created_at: '2026-12-16T08:00:00Z' },
      { id: 6, domain: 'other.com', created_at: '2026-12-16T08:00:00Z' }
    ])

    const [firstRow, secondRow] = [...host.querySelectorAll('tbody tr')]
    buttonByText(firstRow, 'Delete domain').click()
    await nextTick()
    host.querySelector('[data-alert-action]').click()
    await settle()

    expect(api.deleteSSOAccessAllowedDomain).toHaveBeenCalledWith(5)

    api.deleteSSOAccessAllowedDomain.mockClear()
    buttonByText(secondRow, 'Delete domain').click()
    await nextTick()
    host.querySelector('[data-alert-action]').click()
    await settle()

    expect(api.deleteSSOAccessAllowedDomain).toHaveBeenCalledWith(6)
  })

  it('shows the empty state', async () => {
    await mountDomains()

    expect(host.querySelector('tbody').textContent).toContain('No domains whitelisted.')
  })

  it('submits the selected agent role and falls back to the default role', async () => {
    await mountDomains()

    const input = host.querySelector('input')
    input.value = 'example.com'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    const select = host.querySelector('form select')
    select.value = '7'
    select.dispatchEvent(new Event('change'))
    await nextTick()
    host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(api.createSSOAccessAllowedDomain).toHaveBeenCalledWith('example.com', true, 7)

    api.createSSOAccessAllowedDomain.mockClear()
    input.value = 'other.com'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(api.createSSOAccessAllowedDomain).toHaveBeenCalledWith('other.com', true, null)
  })

  it('updates the agent role inline for a row', async () => {
    await mountDomains([
      {
        id: 3,
        domain: 'example.com',
        require_email_verified: true,
        role_id: null,
        created_at: '2026-12-16T08:00:00Z'
      },
      {
        id: 4,
        domain: 'other.com',
        require_email_verified: false,
        role_id: 7,
        created_at: '2026-12-16T08:00:00Z'
      }
    ])

    const [firstSelect, secondSelect] = [...host.querySelectorAll('tbody select')]
    expect(firstSelect.value).toBe('default')
    expect(secondSelect.value).toBe('7')

    secondSelect.value = 'default'
    secondSelect.dispatchEvent(new Event('change'))
    await settle()
    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(4, false, null)

    api.updateSSOAccessAllowedDomain.mockClear()
    firstSelect.value = '7'
    firstSelect.dispatchEvent(new Event('change'))
    await settle()
    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(3, true, 7)
  })

  it('keeps the agent role when toggling require_email_verified', async () => {
    await mountDomains([
      {
        id: 2,
        domain: 'example.com',
        require_email_verified: true,
        role_id: 7,
        created_at: '2026-12-16T08:00:00Z'
      }
    ])

    host.querySelector('tbody [role="checkbox"]').click()
    await settle()

    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(2, false, 7)
  })

  it('does not offer the built-in Admin role', async () => {
    await mountDomains()

    const options = [...host.querySelector('form select').options].map((option) =>
      option.textContent.trim()
    )
    expect(options).toEqual(['Default (Agent)', 'Agent', '客服'])
  })

  it('renders an existing null role as the default agent role', async () => {
    await mountDomains([
      {
        id: 1,
        domain: 'example.com',
        require_email_verified: true,
        role_id: null,
        role_name: null,
        created_at: '2026-12-16T08:00:00Z'
      }
    ])

    const select = host.querySelector('tbody select')
    expect(select.value).toBe('default')
    expect(select.querySelector('option[value="default"]').selected).toBe(true)
    expect(select.querySelector('option[value="default"]').textContent).toContain('Default (Agent)')
  })

  it('falls back to the default role when loading roles fails', async () => {
    api.getRoles.mockRejectedValue({ message: 'Roles failed.' })
    await mountDomains()

    const options = [...host.querySelector('form select').options].map((option) =>
      option.textContent.trim()
    )
    expect(options).toEqual(['Default (Agent)'])
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      variant: 'destructive',
      description: 'Roles failed.'
    })
  })
})
