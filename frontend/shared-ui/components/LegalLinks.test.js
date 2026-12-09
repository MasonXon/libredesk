// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import LegalLinks from './LegalLinks.vue'
import { LEGAL_LINKS } from '@shared-ui/constants/legal.js'

describe('LegalLinks', () => {
  it('renders the legal links with English fallback labels', async () => {
    const app = createSSRApp({
      render: () => h(LegalLinks)
    })
    app.config.globalProperties.$t = (key, fallback) => fallback

    const html = await renderToString(app)
    const container = document.createElement('div')
    container.innerHTML = html
    const anchors = container.querySelectorAll('nav a')

    expect(anchors).toHaveLength(3)
    expect([...anchors].map((anchor) => anchor.getAttribute('href'))).toEqual(
      LEGAL_LINKS.map((link) => link.href)
    )
    expect([...anchors].map((anchor) => anchor.textContent.trim())).toEqual(
      LEGAL_LINKS.map((link) => link.label)
    )
    for (const anchor of anchors) {
      expect(anchor.getAttribute('target')).toBe('_blank')
      expect(anchor.getAttribute('rel')).toBe('noopener noreferrer')
    }
  })
})
