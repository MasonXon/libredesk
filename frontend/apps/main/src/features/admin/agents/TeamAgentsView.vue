<template>
  <div class="space-y-6">
    <template v-if="groups.length || unassigned.length">
      <section v-for="group in groups" :key="group.team.id" class="space-y-2">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-sm font-semibold text-foreground">
            {{ group.team.emoji ? `${group.team.emoji} ` : '' }}{{ group.team.name }}
          </h2>
          <span class="text-sm text-muted-foreground">
            {{ t('admin.agent.memberCount', { count: group.agents.length }) }}
          </span>
          <router-link :to="{ name: 'edit-team', params: { id: group.team.id } }" class="ml-auto">
            <Button variant="outline" size="sm">
              <Pencil aria-hidden="true" />
              {{ t('globals.messages.edit') }}
            </Button>
          </router-link>
        </div>
        <DataTable
          :columns="columns"
          :data="group.agents"
          :searchable="false"
          :loading="false"
          :empty-text="t('admin.agent.noMembers')"
        />
      </section>

      <section v-if="unassigned.length" class="space-y-2">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-sm font-semibold text-foreground">
            {{ t('admin.agent.ungrouped') }}
          </h2>
          <span class="text-sm text-muted-foreground">
            {{ t('admin.agent.memberCount', { count: unassigned.length }) }}
          </span>
        </div>
        <DataTable
          :columns="columns"
          :data="unassigned"
          :searchable="false"
          :loading="false"
          :empty-text="t('admin.agent.noMembers')"
        />
      </section>
    </template>

    <div
      v-else-if="!loading"
      class="flex flex-col items-center justify-center gap-2 rounded-xl border border-border bg-card p-8 text-center shadow-sm"
    >
      <Ghost class="h-8 w-8 text-muted-foreground/50" aria-hidden="true" />
      <p class="text-sm font-medium text-muted-foreground">
        {{ t('globals.messages.noResultsFound') }}
      </p>
    </div>
  </div>
</template>

<script setup>
import { Ghost, Pencil } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import DataTable from '@main/components/datatable/DataTable.vue'
import { Button } from '@shared-ui/components/ui/button'

defineProps({
  groups: { type: Array, default: () => [] },
  unassigned: { type: Array, default: () => [] },
  columns: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const { t } = useI18n()
</script>
