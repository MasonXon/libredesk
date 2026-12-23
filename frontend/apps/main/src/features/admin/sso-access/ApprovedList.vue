<template>
  <DataTable
    :searchable="false"
    :columns="columns"
    :data="requests"
    :emptyText="$t('ssoAccess.approvedEmpty')"
    :loading="loading"
  />
</template>

<script setup>
import { h } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@main/components/datatable/DataTable.vue'
import TableDate from '@main/components/table/TableDate.vue'
import { formatPersonName } from '@shared-ui/utils/string'

defineProps({
  requests: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const { t } = useI18n()

const columns = [
  {
    accessorKey: 'email',
    header: () => h('div', null, t('globals.terms.email')),
    cell: ({ row }) => h('div', null, row.getValue('email'))
  },
  {
    id: 'name',
    accessorFn: (row) => formatPersonName(row),
    header: () => h('div', null, t('globals.terms.name')),
    cell: ({ row }) => h('div', null, formatPersonName(row.original) || '—')
  },
  {
    accessorKey: 'decision',
    header: () => h('div', null, t('ssoAccess.decision')),
    cell: ({ row }) => {
      const decision = row.getValue('decision')
      if (decision === 'agent') return h('div', null, t('ssoAccess.decisionAgent'))
      if (decision === 'contact') return h('div', null, t('ssoAccess.decisionContact'))
      return h('div', null, '—')
    }
  },
  {
    accessorKey: 'source',
    header: () => h('div', null, t('ssoAccess.source')),
    cell: ({ row }) => {
      const key =
        row.getValue('source') === 'portal' ? 'ssoAccess.sourcePortal' : 'ssoAccess.sourceAgent'
      return h('div', null, t(key))
    }
  },
  {
    accessorKey: 'provider_name',
    header: () => h('div', null, t('globals.terms.provider')),
    cell: ({ row }) => h('div', null, row.getValue('provider_name') || '—')
  },
  {
    accessorKey: 'decided_at',
    meta: { compact: true },
    enableGlobalFilter: false,
    header: () => h('div', null, t('ssoAccess.approvedAt')),
    cell: ({ row }) =>
      row.original.decided_by == null
        ? h('div', null, t('ssoAccess.automatic'))
        : h(TableDate, { value: row.getValue('decided_at') })
  }
]
</script>
