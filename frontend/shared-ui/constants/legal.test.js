import { describe, expect, it } from 'vitest'
import { REPO, buildLegalLinks } from './legal.js'

describe('buildLegalLinks', () => {
  it('uses the release tag as the ref for versioned builds', () => {
    const links = buildLegalLinks('v2.11.0-rc.2')

    expect(links.map((link) => link.href)).toEqual([
      `${REPO}/tree/v2.11.0-rc.2`,
      `${REPO}/blob/v2.11.0-rc.2/LICENSE`,
      `${REPO}/blob/v2.11.0-rc.2/NOTICE`
    ])
  })

  it.each([undefined, 'unknown-version'])('falls back to main for %s', (version) => {
    const links = buildLegalLinks(version)

    expect(links.map((link) => link.href)).toEqual([
      `${REPO}/tree/main`,
      `${REPO}/blob/main/LICENSE`,
      `${REPO}/blob/main/NOTICE`
    ])
  })
})
