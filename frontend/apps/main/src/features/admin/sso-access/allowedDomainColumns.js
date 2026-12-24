import { h } from 'vue'
import { Button } from '@shared-ui/components/ui/button'
import { Checkbox } from '@shared-ui/components/ui/checkbox'
import TableDate from '@main/components/table/TableDate.vue'
import AgentRoleSelect from '@main/features/admin/sso-access/AgentRoleSelect.vue'

export const createColumns = (
  t,
  { roles, onDelete, onToggleRequireEmailVerified, onChangeRole }
) => [
  {
    accessorKey: 'domain',
    header: () => h('div', null, t('ssoAccess.domain')),
    cell: ({ row }) => h('div', null, row.getValue('domain'))
  },
  {
    id: 'role_id',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('ssoAccess.agentRole')),
    cell: ({ row }) =>
      h(AgentRoleSelect, {
        modelValue: row.original.role_id ?? null,
        roles: roles.value,
        ariaLabel: t('ssoAccess.agentRole') + ': ' + row.original.domain,
        'onUpdate:modelValue': (roleId) => onChangeRole(row.original, roleId)
      })
  },
  {
    accessorKey: 'require_email_verified',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('ssoAccess.requireEmailVerified')),
    cell: ({ row }) =>
      h(Checkbox, {
        checked: row.original.require_email_verified,
        'aria-label': t('ssoAccess.requireEmailVerified') + ': ' + row.original.domain,
        'onUpdate:checked': (checked) => onToggleRequireEmailVerified(row.original, checked)
      })
  },
  {
    accessorKey: 'created_at',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('globals.terms.createdAt')),
    cell: ({ row }) => h(TableDate, { value: row.getValue('created_at') })
  },
  {
    id: 'actions',
    enableHiding: false,
    enableSorting: false,
    cell: ({ row }) =>
      h(
        Button,
        {
          type: 'button',
          size: 'sm',
          variant: 'ghost',
          class: 'text-destructive hover:text-destructive',
          onClick: () => onDelete(row.original)
        },
        () => t('ssoAccess.deleteDomain')
      )
  }
]
