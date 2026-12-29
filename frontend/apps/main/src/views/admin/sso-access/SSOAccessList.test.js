// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const { api, emitter, reviewDialog } = vi.hoisted(() => ({
  api: {
    getSSOAccessRequests: vi.fn(),
    getApprovedSSOAccessRequests: vi.fn(),
    getSSOAccessAllowedDomains: vi.fn(),
    createSSOAccessAllowedDomain: vi.fn(),
    updateSSOAccessAllowedDomain: vi.fn(),
    deleteSSOAccessAllowedDomain: vi.fn(),
    rejectSSOAccessRequest: vi.fn()
  },
  emitter: { emit: vi.fn() },
  reviewDialog: { props: null }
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
vi.mock('@main/layouts/admin/AdminToolbar.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup:
        (_, { slots }) =>
        () =>
          h('div', [slots.left?.(), slots.default?.()])
    }
  }
})
vi.mock('@main/components/layout/LoadingOverlay.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup:
        (_, { slots }) =>
        () =>
          h('div', slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/tabs', async () => {
  const { computed, h, inject, provide } = await import('vue')
  return {
    Tabs: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { attrs, emit, slots }) => {
        provide('tabsContext', {
          active: computed(() => props.modelValue),
          select: (value) => emit('update:modelValue', value)
        })
        return () => h('div', attrs, slots.default?.())
      }
    },
    TabsList: {
      setup:
        (_, { attrs, slots }) =>
        () =>
          h('div', attrs, slots.default?.())
    },
    TabsTrigger: {
      props: ['value'],
      setup: (props, { attrs, slots }) => {
        const tabs = inject('tabsContext')
        return () =>
          h(
            'button',
            {
              ...attrs,
              type: 'button',
              onClick: () => tabs.select(props.value)
            },
            slots.default?.()
          )
      }
    },
    TabsContent: {
      props: ['value'],
      setup: (props, { slots }) => {
        const tabs = inject('tabsContext')
        return () => (tabs.active.value === props.value ? h('div', slots.default?.()) : null)
      }
    }
  }
})
vi.mock('@main/features/admin/sso-access/ReviewDialog.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['open', 'request'],
      emits: ['update:open', 'reviewed'],
      setup: (props) => {
        reviewDialog.props = props
        return () =>
          props.open ? h('div', { 'data-testid': 'review-dialog' }, props.request.email) : null
      }
    }
  }
})
vi.mock('@main/features/admin/sso-access/ApprovedList.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['requests', 'loading'],
      setup: (props) => () =>
        h(
          'div',
          { 'data-testid': 'approved-list' },
          props.requests.map((request) => request.email).join(',')
        )
    }
  }
})
vi.mock('@main/features/admin/sso-access/AllowedDomains.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['domains', 'loading'],
      emits: ['changed'],
      setup:
        (props, { emit }) =>
        () =>
          h('div', { 'data-testid': 'allowed-domains' }, [
            h('span', null, props.domains.map((domain) => domain.domain).join(',')),
            h(
              'button',
              {
                type: 'button',
                'data-allowed-changed': 'true',
                onClick: () => emit('changed')
              },
              'changed'
            )
          ])
    }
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

import SSOAccessList from './SSOAccessList.vue'

const translations = {
  'globals.terms.email': 'Email',
  'globals.terms.name': 'Name',
  'globals.terms.provider': 'Provider',
  'globals.terms.search': 'Search',
  'globals.terms.loading': 'Loading',
  'globals.messages.clearSearch': 'Clear search',
  'globals.messages.noResultsFound': 'No results found',
  'globals.messages.cancel': 'Cancel',
  'ssoAccess.title': 'Approvals',
  'ssoAccess.description': 'Review SSO access requests.',
  'ssoAccess.empty': 'No pending requests.',
  'ssoAccess.tabPending': 'Pending',
  'ssoAccess.tabApproved': 'Approved',
  'ssoAccess.tabWhitelist': 'Whitelist',
  'ssoAccess.review': 'Review',
  'ssoAccess.reject': 'Reject',
  'ssoAccess.rejectConfirm': 'Reject this request?',
  'ssoAccess.requestedAt': 'Requested',
  'ssoAccess.source': 'Sign-in source',
  'ssoAccess.sourceAgent': 'Agent sign-in',
  'ssoAccess.sourcePortal': 'Customer portal',
  'ssoAccess.emailVerified': 'Email verified',
  'ssoAccess.emailUnverified': 'Email not verified',
  'ssoAccess.rejected': 'Access request rejected.'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

const request = {
  id: 7,
  email: 'new@example.com',
  first_name: 'New',
  last_name: 'Person',
  source: 'agent',
  provider_name: 'Okta',
  email_verified: true,
  status: 'pending',
  created_at: '2026-12-16T08:00:00Z'
}

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountList = async () => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(SSOAccessList)
  app.use(i18n)
  app.mount(host)
  await settle()
}

const buttonByText = (container, text) =>
  [...container.querySelectorAll('button')].find((button) => button.textContent.trim() === text)

beforeEach(() => {
  vi.clearAllMocks()
  reviewDialog.props = null
  api.getSSOAccessRequests.mockResolvedValue({ data: { data: [] } })
  api.getApprovedSSOAccessRequests.mockResolvedValue({ data: { data: [] } })
  api.getSSOAccessAllowedDomains.mockResolvedValue({ data: { data: [] } })
  api.rejectSSOAccessRequest.mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('SSO access request list', () => {
  it('renders a pending request and opens the review dialog', async () => {
    api.getSSOAccessRequests.mockResolvedValue({ data: { data: [request] } })
    await mountList()

    expect(host.querySelector('tbody').textContent).toContain('new@example.com')
    expect(host.querySelector('tbody').textContent).toContain('New Person')
    expect(host.querySelector('tbody').textContent).toContain('Agent sign-in')
    expect(host.querySelector('tbody').textContent).toContain('Okta')
    expect(host.querySelector('tbody').textContent).toContain('Email verified')

    buttonByText(host.querySelector('tbody'), 'Review').click()
    await nextTick()

    expect(reviewDialog.props.open).toBe(true)
    expect(reviewDialog.props.request).toEqual(request)
    expect(host.querySelector('[data-testid="review-dialog"]').textContent).toBe('new@example.com')
  })

  it('shows the pending requests empty state', async () => {
    await mountList()

    expect(host.querySelector('tbody').textContent).toContain('No pending requests.')
  })

  it('rejects after confirmation and refreshes the list', async () => {
    api.getSSOAccessRequests.mockResolvedValue({ data: { data: [request] } })
    await mountList()

    buttonByText(host.querySelector('tbody'), 'Reject').click()
    await nextTick()
    expect(host.textContent).toContain('Reject this request?')

    host.querySelector('[data-alert-action]').click()
    await settle()

    expect(api.rejectSSOAccessRequest).toHaveBeenCalledWith(7)
    expect(api.getSSOAccessRequests).toHaveBeenCalledTimes(2)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Access request rejected.'
    })
  })

  it('loads only the pending tab on mount', async () => {
    await mountList()

    expect(api.getSSOAccessRequests).toHaveBeenCalledTimes(1)
    expect(api.getApprovedSSOAccessRequests).not.toHaveBeenCalled()
    expect(api.getSSOAccessAllowedDomains).not.toHaveBeenCalled()
  })

  it('loads approved requests when switching to the approved tab', async () => {
    api.getApprovedSSOAccessRequests.mockResolvedValue({
      data: { data: [{ ...request, id: 8, email: 'approved@example.com', status: 'approved' }] }
    })
    await mountList()

    buttonByText(host, 'Approved').click()
    await settle()

    expect(api.getApprovedSSOAccessRequests).toHaveBeenCalledTimes(1)
    expect(host.querySelector('[data-testid="approved-list"]').textContent).toContain(
      'approved@example.com'
    )
  })

  it('loads the whitelist and refreshes it after a change', async () => {
    api.getSSOAccessAllowedDomains.mockResolvedValue({
      data: { data: [{ id: 1, domain: 'example.com', created_at: '2026-12-16T08:00:00Z' }] }
    })
    await mountList()

    buttonByText(host, 'Whitelist').click()
    await settle()

    expect(api.getSSOAccessAllowedDomains).toHaveBeenCalledTimes(1)
    expect(host.querySelector('[data-testid="allowed-domains"]').textContent).toContain(
      'example.com'
    )

    host.querySelector('[data-allowed-changed]').click()
    await settle()

    expect(api.getSSOAccessAllowedDomains).toHaveBeenCalledTimes(2)
  })
})
