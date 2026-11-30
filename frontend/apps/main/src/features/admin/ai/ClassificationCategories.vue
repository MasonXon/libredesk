<template>
  <div class="space-y-3">
    <p class="ui-description">{{ t('admin.ai.assistant.categoriesHint') }}</p>

    <p v-if="!modelValue.length" class="ui-description">
      {{ t('admin.ai.assistant.categoriesEmpty') }}
    </p>

    <div
      v-for="(category, index) in modelValue"
      :key="index"
      class="rounded-md border border-border p-4 space-y-3"
    >
      <div class="flex items-center justify-between">
        <span class="text-sm font-medium">{{ t('admin.ai.assistant.category', { n: index + 1 }) }}</span>
        <Button type="button" variant="ghost" size="sm" @click="removeCategory(index)">
          {{ t('globals.terms.remove') }}
        </Button>
      </div>

      <div class="grid gap-3 md:grid-cols-2">
        <div class="space-y-1">
          <label class="text-sm font-medium leading-none">
            {{ t('admin.ai.assistant.categoryKey') }}
          </label>
          <Input
            type="text"
            :modelValue="category.key"
            @update:modelValue="(value) => updateCategory(index, 'key', value)"
          />
        </div>
        <div class="space-y-1">
          <label class="text-sm font-medium leading-none">
            {{ t('admin.ai.assistant.categoryDescription') }}
          </label>
          <Input
            type="text"
            :modelValue="category.description"
            @update:modelValue="(value) => updateCategory(index, 'description', value)"
          />
        </div>
      </div>

      <div class="grid gap-3 md:grid-cols-3">
        <div class="space-y-1">
          <label class="text-sm font-medium leading-none">
            {{ t('admin.ai.assistant.categoryTeam') }}
          </label>
          <Select
            :modelValue="String(category.team_id || 0)"
            @update:modelValue="(value) => updateCategory(index, 'team_id', Number(value))"
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value="0">{{ t('globals.terms.none') }}</SelectItem>
                <SelectItem v-for="team in teams" :key="team.id" :value="String(team.id)">
                  {{ team.name }}
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-1">
          <label class="text-sm font-medium leading-none">
            {{ t('admin.ai.assistant.categorySLAPolicy') }}
          </label>
          <Select
            :modelValue="String(category.sla_policy_id || 0)"
            @update:modelValue="(value) => updateCategory(index, 'sla_policy_id', Number(value))"
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value="0">{{ t('globals.terms.none') }}</SelectItem>
                <SelectItem v-for="policy in slaPolicies" :key="policy.id" :value="String(policy.id)">
                  {{ policy.name }}
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-1">
          <label class="text-sm font-medium leading-none">
            {{ t('admin.ai.assistant.categoryPriority') }}
          </label>
          <Select
            :modelValue="String(category.priority_id || 0)"
            @update:modelValue="(value) => updateCategory(index, 'priority_id', Number(value))"
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value="0">{{ t('globals.terms.none') }}</SelectItem>
                <SelectItem v-for="priority in priorities" :key="priority.id" :value="String(priority.id)">
                  {{ priority.name }}
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div class="space-y-1">
        <label class="text-sm font-medium leading-none">
          {{ t('admin.ai.assistant.categoryTags') }}
        </label>
        <TagsInput
          :modelValue="category.tags || []"
          @update:modelValue="(value) => updateCategory(index, 'tags', value)"
        >
          <TagsInputItem
            v-for="item in category.tags || []"
            :key="item"
            :value="item"
          >
            <TagsInputItemText />
            <TagsInputItemDelete />
          </TagsInputItem>
          <TagsInputInput :placeholder="t('admin.ai.assistant.categoryTagsPlaceholder')" />
        </TagsInput>
      </div>
    </div>

    <Button type="button" variant="outline" @click="addCategory">
      {{ t('admin.ai.assistant.addCategory') }}
    </Button>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { Input } from '@shared-ui/components/ui/input/index.js'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select/index.js'
import {
  TagsInput,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText
} from '@shared-ui/components/ui/tags-input/index.js'
import api from '@/api'

const props = defineProps({
  modelValue: { type: Array, default: () => [] }
})
const emit = defineEmits(['update:modelValue'])

const { t } = useI18n()
const teams = ref([])
const slaPolicies = ref([])
const priorities = ref([])

const emptyCategory = () => ({
  key: '',
  description: '',
  team_id: 0,
  sla_policy_id: 0,
  priority_id: 0,
  tags: []
})

const addCategory = () => {
  emit('update:modelValue', [...props.modelValue, emptyCategory()])
}

const removeCategory = (index) => {
  emit(
    'update:modelValue',
    props.modelValue.filter((_, i) => i !== index)
  )
}

const updateCategory = (index, key, value) => {
  const next = props.modelValue.map((category, i) =>
    i === index ? { ...category, [key]: value } : category
  )
  emit('update:modelValue', next)
}

onMounted(async () => {
  try {
    const [teamsResp, slaResp, priorityResp] = await Promise.all([
      api.getTeamsCompact(),
      api.getAllSLAs(),
      api.getPriorities()
    ])
    teams.value = teamsResp.data.data || []
    slaPolicies.value = slaResp.data.data || []
    priorities.value = priorityResp.data.data || []
  } catch (error) {
    // The dropdowns stay empty, the categories can still be edited by key.
  }
})
</script>
