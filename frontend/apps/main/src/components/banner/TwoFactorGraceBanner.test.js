// @vitest-environment jsdom
import { createApp, h, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import TwoFactorGraceBanner from './TwoFactorGraceBanner.vue'
import { usePortalStore } from '@main/stores/portal'

vi.mock('@main/api', () => ({ default: { getPortalSession: vi.fn(), logout: vi.fn() } }))

const routes = ['/account/profile', '/inboxes/all', '/portal/account/profile']
  .map(path => ({ path, component: { template: '<div />' } }))

let app
let host
let router

const mountBanner = async (path, { deadline, contact = false } = {}) => {
  const pinia = createPinia()
  setActivePinia(pinia)
  router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  await router.isReady()

  const portalStore = usePortalStore(pinia)
  portalStore.authenticated = true
  portalStore.user = { type: contact ? 'contact' : 'agent' }
  portalStore.twoFactorDeadline = deadline ?? Math.floor(Date.now() / 1000) + 3600

  host = document.createElement('div')
  document.body.appendChild(host)
  app = createApp({ render: () => h(TwoFactorGraceBanner) })
  app.use(pinia)
  app.use(router)
  app.config.globalProperties.$t = (key, params) => `${key}:${params.hours}`
  app.mount(host)
  await nextTick()
}

afterEach(() => {
  app?.unmount()
  host?.remove()
})

describe('two-factor grace banner', () => {
  it('stays visible on a normal profile page during the grace period', async () => {
    await mountBanner('/account/profile')

    expect(host.textContent).toContain('account.twoFactorGraceNotice')
  })

  it('hides only on the setup page', async () => {
    await mountBanner('/account/profile?setup2fa=1')

    expect(host.textContent).not.toContain('account.twoFactorGraceNotice')
  })

  it('keeps the contact banner on a normal portal profile page', async () => {
    await mountBanner('/portal/account/profile', { contact: true })

    expect(host.textContent).toContain('account.twoFactorGraceNotice')
  })

  it('redirects to setup when the deadline passes outside setup', async () => {
    await mountBanner('/inboxes/all', { deadline: Math.floor(Date.now() / 1000) - 1 })

    await vi.waitFor(() => {
      expect(router.currentRoute.value.fullPath).toBe('/account/profile?setup2fa=1&next=%2Finboxes%2Fall')
    })
  })
})
