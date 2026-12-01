import { h } from 'vue'
import { RouterLink } from 'vue-router'
import dropdown from './dataTableDropdown.vue'
import TableDate from '@main/components/table/TableDate.vue'
import { Badge } from '@shared-ui/components/ui/badge'

export const createColumns = (t) => [
  {
    accessorKey: 'name',
    header: function () {
      return h('div', null, t('globals.terms.name'))
    },
    cell: function ({ row }) {
      return h(
        'div',
        null,
        h(
          RouterLink,
          {
            to: {
              name: `edit-${row.original.provider}-integration`,
              params: { id: row.original.id }
            },
            class: 'text-foreground font-medium hover:underline'
          },
          () => row.getValue('name')
        )
      )
    }
  },
  {
    accessorKey: 'enabled',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('globals.terms.enabled')),
    cell: ({ row }) => {
      const enabled = row.getValue('enabled')
      return h('div', { class: 'flex items-center' }, [
        h(
          Badge,
          {
            variant: enabled ? 'success' : 'secondary',
            class: 'text-xs'
          },
          () => (enabled ? t('globals.terms.enabled') : t('globals.terms.disabled'))
        )
      ])
    }
  },
  {
    accessorKey: 'sync_interval',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('admin.integrations.syncInterval')),
    cell: ({ row }) => h('div', { class: 'font-mono text-xs' }, row.getValue('sync_interval'))
  },
  {
    id: 'redaction_enabled',
    accessorFn: (row) => row.redaction_enabled || row.ai_redaction_enabled,
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('admin.integrations.redaction')),
    cell: ({ row }) => {
      const enabled = row.getValue('redaction_enabled')
      return h('div', { class: 'flex items-center' }, [
        h(
          Badge,
          {
            variant: enabled ? 'success' : 'secondary',
            class: 'text-xs'
          },
          () => (enabled ? t('globals.terms.enabled') : t('globals.terms.disabled'))
        )
      ])
    }
  },
  {
    accessorKey: 'updated_at',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('globals.terms.updatedAt')),
    cell: ({ row }) => h(TableDate, { value: row.getValue('updated_at') })
  },
  {
    id: 'actions',
    enableHiding: false,
    enableSorting: false,
    cell: ({ row }) => {
      const integration = row.original
      return h('div', { class: 'relative' }, h(dropdown, { integration }))
    }
  }
]
