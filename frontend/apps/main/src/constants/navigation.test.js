import { describe, expect, it } from 'vitest'
import {
  accountNavItems,
  adminNavItems,
  isAccountPath,
  isPortalAccountPath,
  portalAccountNavItems
} from './navigation.js'
import { filterNavItems } from '../utils/nav-permissions.js'

const integrationsGroup = adminNavItems.find((item) =>
  item.children?.some((child) => child.href === '/admin/webhooks')
)
const teammateGroup = adminNavItems.find((item) => item.titleKey === 'globals.terms.teammate')

describe('admin navigation', () => {
  it('lists integrations before webhooks and context links', () => {
    expect(integrationsGroup.children.map((child) => child.href)).toEqual([
      '/admin/integrations/gitlab',
      '/admin/integrations/github',
      '/admin/integrations/scion',
      '/admin/webhooks',
      '/admin/context-links'
    ])
  })

  it('configures GitLab, GitHub and Scion integration entries', () => {
    expect(integrationsGroup.children[0]).toEqual({
      titleKey: 'admin.integrations.gitlab',
      href: '/admin/integrations/gitlab',
      createRouteName: 'new-gitlab-integration',
      permission: 'integrations:manage',
      icon: 'Gitlab'
    })
    expect(integrationsGroup.children[1]).toEqual({
      titleKey: 'admin.integrations.github',
      href: '/admin/integrations/github',
      createRouteName: 'new-github-integration',
      permission: 'integrations:manage',
      icon: 'Github'
    })
    expect(integrationsGroup.children[2]).toEqual({
      titleKey: 'admin.integrations.scion',
      href: '/admin/integrations/scion',
      createRouteName: 'new-scion-integration',
      permission: 'integrations:manage',
      icon: 'GitBranch'
    })
  })

  it('no longer links to the old integration settings page', () => {
    const hrefs = adminNavItems.flatMap((item) => item.children ?? []).map((child) => child.href)
    expect(hrefs).not.toContain('/admin/integrations')
  })

  it('offers SSO approvals after roles to users managers', () => {
    const item = teammateGroup.children.find((child) => child.href === '/admin/sso/requests')
    expect(item).toEqual({
      titleKey: 'ssoAccess.title',
      href: '/admin/sso/requests',
      permission: 'users:manage',
      isTitleKeyPlural: true,
      icon: 'UserCheck'
    })

    const hrefs = filterNavItems(adminNavItems, (permission) => permission === 'users:manage')
      .flatMap((group) => group.children ?? [])
      .map((child) => child.href)
    expect(hrefs).toContain('/admin/sso/requests')

    const teammateHrefs = teammateGroup.children.map((child) => child.href)
    expect(teammateHrefs.indexOf('/admin/sso/requests')).toBe(
      teammateHrefs.indexOf('/admin/teams/roles') + 1
    )
    expect(teammateHrefs.indexOf('/admin/teams/activity-log')).toBe(
      teammateHrefs.indexOf('/admin/sso/requests') + 1
    )
  })

  it('hides pending SSO approvals from SSO-only managers', () => {
    const hrefs = filterNavItems(adminNavItems, (permission) => permission === 'oidc:manage')
      .flatMap((group) => group.children ?? [])
      .map((child) => child.href)
    expect(hrefs).not.toContain('/admin/sso/requests')
  })
})

describe('account navigation', () => {
  it('keeps portal account pages limited to profile and preferences', () => {
    expect(accountNavItems.map((item) => item.href)).toEqual([
      '/account/profile',
      '/account/preferences',
      '/account/notifications'
    ])
    expect(portalAccountNavItems.map((item) => item.href)).toEqual([
      '/portal/account/profile',
      '/portal/account/preferences'
    ])
  })

  it('matches account paths without matching unrelated prefixes', () => {
    expect(isAccountPath('/account')).toBe(true)
    expect(isAccountPath('/account/profile')).toBe(true)
    expect(isAccountPath('/portal/account/profile')).toBe(true)
    expect(isAccountPath('/accounting')).toBe(false)
    expect(isPortalAccountPath('/portal/account')).toBe(true)
    expect(isPortalAccountPath('/portal/account/preferences')).toBe(true)
    expect(isPortalAccountPath('/account/profile')).toBe(false)
  })
})
