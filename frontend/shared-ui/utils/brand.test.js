import { describe, test, expect } from 'vitest'
import { resolveBrandName } from './brand'

describe('resolveBrandName', () => {
  test('prefers the brand name', () => {
    expect(resolveBrandName({ 'app.brand_name': 'Acme', 'app.site_name': 'Support' })).toBe('Acme')
  })

  test('falls back to the site name', () => {
    expect(resolveBrandName({ 'app.brand_name': '', 'app.site_name': 'Support' })).toBe('Support')
  })

  test('returns an empty string when neither is set', () => {
    expect(resolveBrandName({})).toBe('')
    expect(resolveBrandName(undefined)).toBe('')
  })
})
