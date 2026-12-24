// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { oidcErrorKey, oidcErrorKeys } from './UserLoginView.vue'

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

describe('oidcErrorKey', () => {
  it('uses portal copy for portal SSO errors', () => {
    expect(oidcErrorKey('oidc_email_unverified', 'portal')).toBe('portal.oidcEmailUnverified')
    expect(oidcErrorKey('oidc', 'portal')).toBe('portal.oidcFailed')
    expect(oidcErrorKey('oidc_pending_approval', 'portal')).toBe('portal.oidcPendingApproval')
    expect(oidcErrorKey('oidc_request_rejected', 'portal')).toBe('portal.oidcRequestRejected')
    expect(oidcErrorKey('agent_email', 'portal')).toBe('portal.agentEmail')
    expect(oidcErrorKey('disabled', 'portal')).toBe('portal.accountDisabled')
  })

  it('keeps agent copy for agent SSO errors and unknown codes', () => {
    expect(oidcErrorKey('oidc_email_not_verified', 'agent')).toBe('auth.oidcEmailNotVerified')
    expect(oidcErrorKey('oidc_pending_approval', 'agent')).toBe('auth.oidcPendingApproval')
    expect(oidcErrorKey('oidc_unknown_code', 'agent')).toBe('auth.oidcLoginFailed')
  })
})
