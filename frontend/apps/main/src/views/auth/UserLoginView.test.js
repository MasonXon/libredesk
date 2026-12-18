// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { oidcErrorKeys } from './UserLoginView.vue'

describe('login SSO approval notices', () => {
  it('maps pending approval to a neutral notice key', () => {
    expect(oidcErrorKeys.oidc_pending_approval).toBe('auth.oidcPendingApproval')
  })

  it('maps a rejected request to an error key', () => {
    expect(oidcErrorKeys.oidc_request_rejected).toBe('auth.oidcRequestRejected')
  })

  it('maps an account role mismatch to the customer tab hint', () => {
    expect(oidcErrorKeys.oidc_role_mismatch).toBe('auth.oidcRoleMismatch')
  })
})
