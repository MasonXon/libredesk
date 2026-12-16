// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

const { api, emitter, reviewDialog } = vi.hoisted(() => ({
  api: {
    getSSOAccessRequests: vi.fn(),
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
      setup: (_, { slots }) => () => h('div', slots.default?.())
    }
  }
})
vi.mock('@main/components/layout/LoadingOverlay.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots }) => () => h('div', slots.default?.())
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
          props.open
            ? h('div', { 'data-testid': 'review-dialog' }, props.request.email)
            : null
      }
    }
  }
})
vi.mock('@shared-ui/components/ui/alert-dialog', async () => {
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    AlertDialog: container(),
    AlertDialogContent: container(),
    AlertDialogDescription: container('p'),
    AlertDialogFooter: container(),
    AlertDialogHeader: container(),
    AlertDialogTitle: container('h2'),
    AlertDialogCancel: container('button'),
    AlertDialogAction: {
      setup: (_, { slots, attrs }) => () =>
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
  'ssoAccess.title': 'Pending approvals',
  'ssoAccess.description': 'Review new SSO sign-ins.',
  'ssoAccess.empty': 'No pending requests.',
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
  first_name: 'Mei',
  last_name: 'Zhang',
  source: 'agent',
  provider_name: 'Okta',
  email_verified: true,
  status: 'pending',
  created_at: '2026-12-16T08:00:00Z'
}

let app
let container

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountList = async () => {
  container = document.createElement('div')
  document.body.append(container)
  app = createApp(SSOAccessList)
  app.use(i18n)
  app.mount(container)
  await settle()
}

const buttonByText = (root, text) =>
  [...root.querySelectorAll('button')].find((button) => button.textContent.trim() === text)

beforeEach(() => {
  vi.clearAllMocks()
  reviewDialog.props = null
  api.getSSOAccessRequests.mockResolvedValue({ data: { data: [] } })
  api.rejectSSOAccessRequest.mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  container?.remove()
  app = undefined
  container = undefined
})

describe('SSO access request list', () => {
  it('renders a pending request and opens the review dialog', async () => {
    api.getSSOAccessRequests.mockResolvedValue({ data: { data: [request] } })
    await mountList()

    expect(container.querySelector('tbody').textContent).toContain('new@example.com')
    expect(container.querySelector('tbody').textContent).toContain(
      `${request.first_name} ${request.last_name}`
    )
    expect(container.querySelector('tbody').textContent).toContain('Agent sign-in')
    expect(container.querySelector('tbody').textContent).toContain('Okta')
    expect(container.querySelector('tbody').textContent).toContain('Email verified')

    buttonByText(container.querySelector('tbody'), 'Review').click()
    await nextTick()

    expect(reviewDialog.props.open).toBe(true)
    expect(reviewDialog.props.request).toEqual(request)
    expect(container.querySelector('[data-testid="review-dialog"]').textContent).toBe(
      'new@example.com'
    )
  })

  it('shows the pending requests empty state', async () => {
    await mountList()

    expect(container.querySelector('tbody').textContent).toContain('No pending requests.')
  })

  it('rejects after confirmation and refreshes the list', async () => {
    api.getSSOAccessRequests.mockResolvedValue({ data: { data: [request] } })
    await mountList()

    buttonByText(container.querySelector('tbody'), 'Reject').click()
    await nextTick()
    expect(container.textContent).toContain('Reject this request?')

    container.querySelector('[data-alert-action]').click()
    await settle()

    expect(api.rejectSSOAccessRequest).toHaveBeenCalledWith(7)
    expect(api.getSSOAccessRequests).toHaveBeenCalledTimes(2)
    expect(emitter.emit).toHaveBeenCalledWith('show-toast', {
      description: 'Access request rejected.'
    })
  })
})
