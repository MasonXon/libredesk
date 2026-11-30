import { describe, expect, it } from 'vitest'
import { adminNavItems } from './navigation.js'

const integrationsGroup = adminNavItems.find((item) =>
  item.children?.some((child) => child.href === '/admin/webhooks')
)

describe('admin navigation', () => {
  it('lists integrations before webhooks and context links', () => {
    expect(integrationsGroup.children.map((child) => child.href)).toEqual([
      '/admin/integrations/gitlab',
      '/admin/integrations/github',
      '/admin/webhooks',
      '/admin/context-links'
    ])
  })

  it('configures GitLab and GitHub integration entries', () => {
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
  })

  it('no longer links to the old integration settings page', () => {
    const hrefs = adminNavItems.flatMap((item) => item.children ?? []).map((child) => child.href)
    expect(hrefs).not.toContain('/admin/integrations')
  })
})
