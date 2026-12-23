// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createI18n } from 'vue-i18n'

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

import ApprovedList from './ApprovedList.vue'

const translations = {
  'globals.terms.email': 'Email',
  'globals.terms.name': 'Name',
  'globals.terms.provider': 'Provider',
  'globals.terms.loading': 'Loading',
  'globals.messages.noResultsFound': 'No results found',
  'ssoAccess.approvedEmpty': 'No approved requests.',
  'ssoAccess.approvedAt': 'Approved at',
  'ssoAccess.decision': 'Account type',
  'ssoAccess.decisionAgent': 'Agent',
  'ssoAccess.decisionContact': 'Customer',
  'ssoAccess.automatic': 'Automatic',
  'ssoAccess.source': 'Sign-in source',
  'ssoAccess.sourceAgent': 'Agent sign-in',
  'ssoAccess.sourcePortal': 'Customer portal'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const mountList = async (requests) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(ApprovedList, { requests, loading: false })
  app.use(i18n)
  app.mount(host)
  await settle()
}

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('Approved SSO access list', () => {
  it('renders a manually approved request', async () => {
    await mountList([
      {
        id: 1,
        email: 'approved@example.com',
        first_name: 'Approved',
        last_name: 'Person',
        decision: 'contact',
        source: 'portal',
        provider_name: 'Okta',
        decided_by: 3,
        decided_at: '2026-12-16T08:00:00Z'
      }
    ])

    const body = host.querySelector('tbody')
    expect(body.textContent).toContain('approved@example.com')
    expect(body.textContent).toContain('Approved Person')
    expect(body.textContent).toContain('Customer')
    expect(body.textContent).toContain('Customer portal')
    expect(body.textContent).toContain('Okta')
    expect(body.querySelector('time')).not.toBeNull()
    expect(body.textContent).not.toContain('Automatic')
  })

  it('labels allowlist provisioning as automatic', async () => {
    await mountList([
      {
        id: 2,
        email: 'auto@example.com',
        first_name: 'Auto',
        last_name: 'Agent',
        decision: 'agent',
        source: 'agent',
        provider_name: 'Okta',
        decided_by: null,
        decided_at: '2026-12-16T08:00:00Z'
      }
    ])

    const body = host.querySelector('tbody')
    expect(body.textContent).toContain('Agent')
    expect(body.textContent).toContain('Automatic')
    expect(body.querySelector('time')).toBeNull()
  })

  it('shows the approved requests empty state', async () => {
    await mountList([])

    expect(host.querySelector('tbody').textContent).toContain('No approved requests.')
  })
})
