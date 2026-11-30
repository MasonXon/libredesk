import { describe, expect, it } from 'vitest'
import { adminNavItems } from './navigation.js'

const workspaceGroup = adminNavItems.find((item) => item.titleKey === 'globals.terms.workspace')
const integrationsGroup = adminNavItems.find((item) =>
  item.children?.some((child) => child.href === '/admin/webhooks')
)
const integrationItem = integrationsGroup.children.find(
  (child) => child.href === '/admin/integrations'
)

describe('admin navigation', () => {
  it('puts integration settings in the integrations group', () => {
    expect(integrationItem).toEqual({
      titleKey: 'admin.integrations.settings',
      href: '/admin/integrations',
      permission: 'integrations:manage',
      icon: 'Plug'
    })
    expect(integrationsGroup.children[0]).toBe(integrationItem)
  })

  it('removes integration settings from the workspace group', () => {
    expect(workspaceGroup.children.some((child) => child.href === '/admin/integrations')).toBe(
      false
    )
  })
})
