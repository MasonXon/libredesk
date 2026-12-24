<template>
  <AdminSplitLayout :hide-help="route.meta.hideHelp === true">
    <template #content>
      <router-view :key="route.fullPath" />
    </template>

    <template #help>
      <p>{{ $t('admin.integrations.help') }}</p>
      <p>
        {{
          provider === 'gitlab'
            ? $t('admin.integrations.gitlab.help')
            : provider === 'scion'
              ? $t('admin.integrations.scion.help')
              : $t('admin.integrations.github.help')
        }}
      </p>
    </template>
  </AdminSplitLayout>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import AdminSplitLayout from '@/layouts/admin/AdminSplitLayout.vue'

const route = useRoute()
const provider = computed(() => route.meta.provider)
</script>
