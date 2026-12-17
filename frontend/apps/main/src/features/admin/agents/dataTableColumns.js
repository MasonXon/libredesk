import { h } from 'vue'
import { RouterLink } from 'vue-router'
import UserDataTableDropDown from '@/features/admin/agents/dataTableDropdown.vue'
import { Badge } from '@shared-ui/components/ui/badge/index.js'
import TableDate from '@main/components/table/TableDate.vue'
import { formatPersonName } from '@shared-ui/utils/string'

const nameLink = (row, label) =>
  h(RouterLink,
    {
      to: { name: 'edit-agent', params: { id: row.original.id } },
      class: 'text-foreground font-medium hover:underline'
    },
    () => label
  )

// Chinese names read as one string, so the table shows a single name column there.
const fullNameColumn = (t) => ({
  accessorKey: 'first_name',
  header: function () {
    return h('div', null, t('globals.terms.fullName'))
  },
  cell: function ({ row }) {
    return h('div', null, nameLink(row, formatPersonName(row.original)))
  }
})

const firstNameColumn = (t) => ({
  accessorKey: 'first_name',
  header: function () {
    return h('div', null, t('globals.terms.firstName'))
  },
  cell: function ({ row }) {
    return h('div', null, nameLink(row, row.getValue('first_name')))
  }
})

const lastNameColumn = (t) => ({
  accessorKey: 'last_name',
  header: function () {
    return h('div', null, t('globals.terms.lastName'))
  },
  cell: function ({ row }) {
    return h('div', null, row.getValue('last_name'))
  }
})

export const createColumns = (t) => [
  ...(String(window.__APP_LANG__ || '').startsWith('zh')
    ? [fullNameColumn(t)]
    : [firstNameColumn(t), lastNameColumn(t)]),
  {
    accessorKey: 'enabled',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: function () {
      return h('div', null, t('globals.terms.status'))
    },
    cell: function ({ row }) {
      return h(
        'div',
        null,
        h(Badge, { variant: row.getValue('enabled') ? 'success' : 'secondary' }, () =>
          row.getValue('enabled') ? t('globals.terms.enabled') : t('globals.terms.disabled')
        )
      )
    }
  },
  {
    accessorKey: 'totp_enabled',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: function () {
      return h('div', null, t('globals.terms.twoFactor'))
    },
    cell: function ({ row }) {
      return h(
        'div',
        null,
        h(Badge, { variant: row.getValue('totp_enabled') ? 'success' : 'secondary' }, () =>
          row.getValue('totp_enabled')
            ? t('globals.terms.enabled')
            : t('globals.terms.notEnabled')
        )
      )
    }
  },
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
    id: 'teams',
    accessorFn: (row) => (row.teams || []).map((team) => team.name).join(', '),
    header: function () {
      return h('div', null, t('globals.terms.team', 2))
    },
    cell: function ({ row }) {
      const teams = row.original.teams || []
      if (!teams.length) {
        return h('span', { class: 'text-muted-foreground' }, '—')
      }
      return h(
        'div',
        { class: 'flex flex-wrap gap-1' },
        teams.map((team) =>
          h(Badge, { key: team.id, variant: 'secondary' }, () =>
            `${team.emoji ? `${team.emoji} ` : ''}${team.name}`
          )
        )
      )
    }
  },
  {
    accessorKey: 'created_at',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: function () {
      return h('div', null, t('globals.terms.createdAt'))
    },
    cell: function ({ row }) {
      return h(TableDate, { value: row.getValue('created_at') })
    }
  },
  {
    accessorKey: 'updated_at',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: function () {
      return h('div', null, t('globals.terms.updatedAt'))
    },
    cell: function ({ row }) {
      return h(TableDate, { value: row.getValue('updated_at') })
    }
  },
  {
    id: 'actions',
    enableHiding: false,
    enableSorting: false,
    cell: ({ row }) => {
      const user = row.original
      return h(
        'div',
        { class: 'relative' },
        h(UserDataTableDropDown, {
          user
        })
      )
    }
  }
]
