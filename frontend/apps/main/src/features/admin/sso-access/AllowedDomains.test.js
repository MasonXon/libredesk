// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const { api, emitter } = vi.hoisted(() => ({
  api: {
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
  const { h } = await import('vue')
  const passThrough = (tag = 'div') => ({
    setup:
      (_, { slots, attrs }) =>
      () =>
        h(tag, attrs, slots.default?.())
  })
  return {
    AlertDialog: passThrough(),
    AlertDialogContent: passThrough(),
    AlertDialogDescription: passThrough('p'),
    AlertDialogFooter: passThrough(),
    AlertDialogHeader: passThrough(),
    AlertDialogTitle: passThrough('h2'),
    AlertDialogCancel: passThrough('button'),
    AlertDialogAction: {
      setup:
        (_, { slots, attrs }) =>
        () =>
          h(
            'button',
            {
              ...attrs,
              type: 'button',
              'data-alert-action': 'true'
            },
            slots.default?.()
          )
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
  'ssoAccess.requireEmailVerified': 'Require verified email',
  'ssoAccess.domainUpdated': 'Domain updated.',
  'ssoAccess.domainPlaceholder': 'example.com',
  'ssoAccess.addDomain': 'Add domain',
  'ssoAccess.domainAdded': 'Domain added.',
  'ssoAccess.domainDeleted': 'Domain deleted.',
  'ssoAccess.deleteDomain': 'Delete domain',
  'ssoAccess.deleteDomainConfirm': 'Delete this domain?',
  'ssoAccess.whitelistEmpty': 'No domains whitelisted.',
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

    expect(api.createSSOAccessAllowedDomain).toHaveBeenCalledWith('sub.example.com', true)
    expect(input.value).toBe('')
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Domain added.'
    })
  })

  it('submits require_email_verified false when unchecked and resets after submit', async () => {
    await mountDomains()

    const input = host.querySelector('input')
    input.value = 'sub.example.com'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    host.querySelector('[role="checkbox"]').click()
    await nextTick()
    host.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()

    expect(api.createSSOAccessAllowedDomain).toHaveBeenCalledWith('sub.example.com', false)
    expect(host.querySelector('[role="checkbox"]').getAttribute('data-state')).toBe('checked')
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
    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(1, false)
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

    expect(api.updateSSOAccessAllowedDomain).toHaveBeenCalledWith(1, true)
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
  })

  it('shows the empty state', async () => {
    await mountDomains()

    expect(host.querySelector('tbody').textContent).toContain('No domains whitelisted.')
  })
})
