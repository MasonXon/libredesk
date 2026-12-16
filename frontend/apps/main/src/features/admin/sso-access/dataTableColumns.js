import { h } from 'vue'
import { Badge } from '@shared-ui/components/ui/badge/index.js'
import { Button } from '@shared-ui/components/ui/button/index.js'
import TableDate from '@main/components/table/TableDate.vue'
import { formatPersonName } from '@shared-ui/utils/string'

export const createColumns = (t, { onReview, onReject }) => [
  {
    accessorKey: 'email',
    header: function () {
      return h('div', null, t('globals.terms.email'))
    },
    cell: function ({ row }) {
      return h('div', null, row.getValue('email'))
    }
  },
  {
    id: 'name',
    accessorFn: (row) => formatPersonName(row),
    header: function () {
      return h('div', null, t('globals.terms.name'))
    },
    cell: function ({ row }) {
      return h('div', null, formatPersonName(row.original) || '—')
    }
  },
  {
    accessorKey: 'source',
    header: function () {
      return h('div', null, t('ssoAccess.source'))
    },
    cell: function ({ row }) {
      const key =
        row.getValue('source') === 'portal'
          ? 'ssoAccess.sourcePortal'
          : 'ssoAccess.sourceAgent'
      return h('div', null, t(key))
    }
  },
  {
    accessorKey: 'provider_name',
    header: function () {
      return h('div', null, t('globals.terms.provider'))
    },
    cell: function ({ row }) {
      return h('div', null, row.getValue('provider_name') || '—')
    }
  },
  {
    accessorKey: 'email_verified',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: function () {
      return h('div', null, t('ssoAccess.emailVerified'))
    },
    cell: function ({ row }) {
      const verified = row.getValue('email_verified')
      return h(Badge, { variant: verified ? 'success' : 'secondary' }, () =>
        verified ? t('ssoAccess.emailVerified') : t('ssoAccess.emailUnverified')
      )
    }
  },
  {
    accessorKey: 'created_at',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: function () {
      return h('div', null, t('ssoAccess.requestedAt'))
    },
    cell: function ({ row }) {
      return h(TableDate, { value: row.getValue('created_at') })
    }
  },
  {
    id: 'actions',
    enableHiding: false,
    enableSorting: false,
    cell: ({ row }) => {
      const request = row.original
      return h('div', { class: 'flex items-center gap-2' }, [
        h(
          Button,
          {
            type: 'button',
            size: 'sm',
            variant: 'outline',
            onClick: () => onReview(request)
          },
          () => t('ssoAccess.review')
        ),
        h(
          Button,
          {
            type: 'button',
            size: 'sm',
            variant: 'ghost',
            class: 'text-destructive hover:text-destructive',
            onClick: () => onReject(request)
          },
          () => t('ssoAccess.reject')
        )
      ])
    }
  }
]
