<template>
  <form @submit="onSubmit" novalidate class="space-y-6 w-full">
    <FormField v-slot="{ componentField, handleChange }" name="enabled">
      <FormItem>
        <SwitchField
          :title="t('globals.terms.enabled')"
          :checked="componentField.modelValue"
          @update:checked="handleChange"
        />
      </FormItem>
    </FormField>

    <FormField v-slot="{ componentField }" name="type">
      <FormItem>
        <FormLabel>{{ t('admin.ai.assistant.type') }}</FormLabel>
        <FormControl>
          <Select v-bind="componentField">
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem
                  v-for="assistantType in assistantTypes"
                  :key="assistantType"
                  :value="assistantType"
                >
                  {{ t(`admin.ai.assistant.typeOption.${assistantType}`) }}
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </FormControl>
        <FormDescription>{{ t('admin.ai.assistant.typeHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-slot="{ componentField }" name="name">
      <FormItem>
        <FormLabel>{{ t('globals.terms.name') }}</FormLabel>
        <FormControl>
          <Input type="text" v-bind="componentField" />
        </FormControl>
        <FormDescription>{{ t('admin.ai.assistant.nameHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <div class="space-y-2">
      <div class="text-sm font-medium leading-none">{{ t('admin.ai.assistant.avatar') }}</div>
      <AvatarUpload
        :src="avatarPreview"
        :initials="avatarInitials"
        :label="t('globals.messages.upload')"
        @upload="onAvatarUpload"
        @remove="onAvatarRemove"
      />
    </div>

    <FormField v-slot="{ componentField }" name="description">
      <FormItem>
        <FormLabel>{{ t('globals.terms.description') }}</FormLabel>
        <FormControl>
          <Textarea
            rows="3"
            :placeholder="t('admin.ai.assistant.descriptionPlaceholder')"
            v-bind="componentField"
          />
        </FormControl>
        <FormDescription>{{ t('admin.ai.assistant.descriptionHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-slot="{ componentField }" name="instructions">
      <FormItem>
        <FormLabel>
          {{
            isClassification
              ? t('admin.ai.assistant.classificationInstructions')
              : t('admin.ai.assistant.instructions')
          }}
        </FormLabel>
        <FormControl>
          <Textarea
            rows="6"
            :placeholder="
              isClassification
                ? t('admin.ai.assistant.classificationInstructionsPlaceholder')
                : t('admin.ai.assistant.instructionsPlaceholder')
            "
            v-bind="componentField"
          />
        </FormControl>
        <FormDescription>
          {{
            isClassification
              ? t('admin.ai.assistant.classificationInstructionsHint')
              : t('admin.ai.assistant.instructionsHint')
          }}
        </FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <template v-if="isSupport">
      <FormField v-slot="{ componentField }" name="expectation">
        <FormItem>
          <FormLabel>{{ t('admin.ai.assistant.expectation') }}</FormLabel>
          <FormControl>
            <Textarea
              rows="2"
              :placeholder="t('admin.ai.assistant.expectationPlaceholder')"
              v-bind="componentField"
            />
          </FormControl>
          <FormDescription>{{ t('admin.ai.assistant.expectationHint') }}</FormDescription>
          <FormMessage />
        </FormItem>
      </FormField>

      <FormGrid compact>
        <FormField v-slot="{ componentField }" name="tone">
          <FormItem>
            <FormLabel>{{ t('admin.ai.assistant.tone') }}</FormLabel>
            <FormControl>
              <Select v-bind="componentField">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem v-for="tone in tones" :key="tone" :value="tone">
                      {{ t(`admin.ai.assistant.toneOption.${tone}`) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="response_length">
          <FormItem>
            <FormLabel>{{ t('admin.ai.assistant.responseLength') }}</FormLabel>
            <FormControl>
              <Select v-bind="componentField">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem v-for="length in responseLengths" :key="length" :value="length">
                      {{ t(`admin.ai.assistant.responseLengthOption.${length}`) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </FormControl>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="max_turns">
          <FormItem>
            <FormLabel>{{ t('admin.ai.assistant.maxTurns') }}</FormLabel>
            <FormControl>
              <Input type="number" min="1" max="20" v-bind="componentField" />
            </FormControl>
            <FormDescription>{{ t('admin.ai.assistant.maxTurnsHint') }}</FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>

      <FormField v-slot="{ componentField, handleChange }" name="languages">
        <FormItem>
          <FormLabel>{{ t('globals.terms.language', 2) }}</FormLabel>
          <FormControl>
            <TagsInput :modelValue="componentField.modelValue" @update:modelValue="handleChange">
              <TagsInputItem v-for="item in componentField.modelValue" :key="item" :value="item">
                <TagsInputItemText />
                <TagsInputItemDelete />
              </TagsInputItem>
              <TagsInputInput :placeholder="t('admin.ai.assistant.languagesPlaceholder')" />
            </TagsInput>
          </FormControl>
          <FormDescription>{{ t('admin.ai.assistant.languagesHint') }}</FormDescription>
          <FormMessage />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField, handleChange, meta }" name="citations_enabled">
        <FormItem>
          <SwitchField
            :title="t('admin.ai.assistant.includeArticleReferences')"
            :description="t('admin.ai.assistant.includeArticleReferencesHint')"
            :checked="componentField.modelValue"
            @update:checked="(value) => handleChange(value, meta.validated)"
          />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField, handleChange }" name="handoff_enabled">
        <FormItem>
          <SwitchField
            :title="t('admin.ai.assistant.offerHandoff')"
            :description="t('admin.ai.assistant.offerHandoffHint')"
            :checked="componentField.modelValue"
            @update:checked="handleChange"
          />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField }" name="fallback_team_id">
        <FormItem>
          <FormLabel>{{ t('admin.ai.assistant.fallbackTeam') }}</FormLabel>
          <FormControl>
            <Select v-bind="componentField">
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="none">{{ t('globals.terms.none') }}</SelectItem>
                  <SelectItem v-for="team in teams" :key="team.id" :value="String(team.id)">
                    {{ team.name }}
                  </SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </FormControl>
          <FormDescription>{{ t('admin.ai.assistant.fallbackTeamHint') }}</FormDescription>
          <FormMessage />
        </FormItem>
      </FormField>

      <FormField v-slot="{ componentField }" name="guardrails">
        <FormItem>
          <FormLabel>{{ t('admin.ai.assistant.guardrails') }}</FormLabel>
          <FormControl>
            <Textarea
              rows="6"
              :placeholder="t('admin.ai.assistant.guardrailsPlaceholder')"
              v-bind="componentField"
            />
          </FormControl>
          <FormDescription>{{ t('admin.ai.assistant.guardrailsHint') }}</FormDescription>
          <FormMessage />
        </FormItem>
      </FormField>

      <div class="space-y-2">
        <div class="text-sm font-medium leading-none">{{ t('admin.ai.assistant.tools') }}</div>
        <p class="ui-description">{{ t('admin.ai.assistant.toolsHint') }}</p>
        <div class="space-y-3 mt-3">
          <div v-for="tool in tools" :key="tool.id" class="flex items-center space-x-2">
            <Checkbox
              :id="`tool-${tool.id}`"
              :checked="selectedToolIds.includes(tool.id)"
              @update:checked="(checked) => toggleTool(tool.id, checked)"
            />
            <label :for="`tool-${tool.id}`" class="text-sm font-medium leading-none cursor-pointer">
              {{ tool.display_name }}
            </label>
          </div>
          <p v-if="!tools.length" class="ui-description">
            {{ t('admin.ai.assistant.toolsEmpty') }}
          </p>
        </div>
      </div>
    </template>

    <template v-if="isClassification">
      <div class="space-y-2">
        <div class="text-sm font-medium leading-none">{{ t('admin.ai.assistant.categories') }}</div>
        <p class="ui-description">{{ t('admin.ai.assistant.categoriesHint') }}</p>
        <ClassificationCategories v-model="categories" />
      </div>

      <FormGrid compact>
        <FormField v-slot="{ componentField }" name="min_confidence">
          <FormItem>
            <FormLabel>{{ t('admin.ai.classification.minConfidence') }}</FormLabel>
            <FormControl>
              <Input type="number" min="0" max="1" step="0.05" v-bind="componentField" />
            </FormControl>
            <FormDescription>
              {{ t('admin.ai.classification.minConfidence.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField v-slot="{ componentField }" name="low_confidence_action">
          <FormItem>
            <FormLabel>{{ t('admin.ai.classification.lowConfidenceAction') }}</FormLabel>
            <FormControl>
              <Select v-bind="componentField">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="skip">
                      {{ t('admin.ai.classification.lowConfidenceActionOption.skip') }}
                    </SelectItem>
                    <SelectItem value="fallback">
                      {{ t('admin.ai.classification.lowConfidenceActionOption.fallback') }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </FormControl>
            <FormDescription>
              {{ t('admin.ai.classification.lowConfidenceAction.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>

        <FormField
          v-if="form.values.low_confidence_action === 'fallback'"
          v-slot="{ componentField }"
          name="fallback_team_id"
        >
          <FormItem>
            <FormLabel>{{ t('admin.ai.classification.fallbackTeam') }}</FormLabel>
            <FormControl>
              <Select v-bind="componentField">
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="none">{{ t('globals.terms.none') }}</SelectItem>
                    <SelectItem v-for="team in teams" :key="team.id" :value="String(team.id)">
                      {{ team.name }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </FormControl>
            <FormDescription>
              {{ t('admin.ai.classification.fallbackTeam.description') }}
            </FormDescription>
            <FormMessage />
          </FormItem>
        </FormField>
      </FormGrid>

      <FormField v-slot="{ componentField }" name="classification_tag">
        <FormItem>
          <FormLabel>{{ t('admin.ai.classification.tag') }}</FormLabel>
          <FormControl>
            <Input type="text" v-bind="componentField" />
          </FormControl>
          <FormDescription>{{ t('admin.ai.classification.tag.description') }}</FormDescription>
          <FormMessage />
        </FormItem>
      </FormField>
    </template>

    <div class="flex justify-end mt-10">
      <Button type="submit" :isLoading="formLoading">
        {{ isEditing ? t('globals.messages.save') : t('globals.messages.create') }}
      </Button>
    </div>
  </form>
</template>

<script setup>
import FormGrid from '@shared-ui/components/FormGrid.vue'
import { computed, ref, watch, onMounted } from 'vue'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import * as z from 'zod'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { Input } from '@shared-ui/components/ui/input/index.js'
import { Textarea } from '@shared-ui/components/ui/textarea/index.js'
import { Checkbox } from '@shared-ui/components/ui/checkbox/index.js'
import {
  TagsInput,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText
} from '@shared-ui/components/ui/tags-input'
import { AvatarUpload } from '@shared-ui/components/ui/avatar'
import ClassificationCategories from '@/features/admin/ai/ClassificationCategories.vue'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select/index.js'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage
} from '@shared-ui/components/ui/form/index.js'
import { useEmitter } from '@/composables/useEmitter.js'
import { EMITTER_EVENTS } from '@/constants/emitterEvents.js'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { useI18n } from 'vue-i18n'
import api from '@/api'

const tones = ['friendly', 'professional', 'neutral', 'casual']
const responseLengths = ['concise', 'balanced', 'detailed']
const assistantTypes = ['support', 'classification']

const props = defineProps({
  initialValues: { type: Object, default: () => ({}) },
  isEditing: { type: Boolean, default: false },
  submitForm: { type: Function, required: true }
})

const { t } = useI18n()
const emitter = useEmitter()
const formLoading = ref(false)
const tools = ref([])
const teams = ref([])
const selectedToolIds = ref([])
const avatarFile = ref(null)
const avatarPreview = ref('')
const removeAvatar = ref(false)
const categories = ref([])

const avatarInitials = computed(
  () => (form.values.name || '').trim().charAt(0).toUpperCase() || 'A'
)

const onAvatarUpload = (file) => {
  if (!file) return
  avatarFile.value = file
  avatarPreview.value = URL.createObjectURL(file)
  removeAvatar.value = false
}

const onAvatarRemove = () => {
  avatarFile.value = null
  avatarPreview.value = ''
  removeAvatar.value = true
}

const form = useForm({
  validationSchema: toTypedSchema(
    z.object({
      name: z
        .string({ required_error: t('globals.messages.required') })
        .min(1, { message: t('globals.messages.required') }),
      type: z.string().optional(),
      description: z.string().optional(),
      expectation: z.string().optional(),
      tone: z.string().optional(),
      response_length: z.string().optional(),
      max_turns: z.coerce
        .number()
        .int()
        .min(1, { message: t('admin.ai.assistant.maxTurnsHint') })
        .max(20, { message: t('admin.ai.assistant.maxTurnsHint') }),
      fallback_team_id: z.string().optional(),
      handoff_enabled: z.boolean().optional(),
      citations_enabled: z.boolean().optional(),
      languages: z.array(z.string()).optional(),
      instructions: z.string().optional(),
      guardrails: z.string().optional(),
      min_confidence: z.coerce.number().min(0).max(1).optional(),
      low_confidence_action: z.string().optional(),
      classification_tag: z.string().optional(),
      enabled: z.boolean().optional()
    })
  ),
  initialValues: {
    name: '',
    type: 'support',
    description: '',
    expectation: '',
    tone: 'friendly',
    response_length: 'balanced',
    max_turns: 6,
    fallback_team_id: 'none',
    handoff_enabled: true,
    citations_enabled: true,
    languages: [],
    instructions: '',
    guardrails: '',
    min_confidence: 0.6,
    low_confidence_action: 'skip',
    classification_tag: '',
    enabled: true
  }
})

const isSupport = computed(() => (form.values.type || 'support') === 'support')
const isClassification = computed(() => form.values.type === 'classification')

const toggleTool = (id, checked) => {
  if (checked) {
    if (!selectedToolIds.value.includes(id)) selectedToolIds.value.push(id)
  } else {
    selectedToolIds.value = selectedToolIds.value.filter((t) => t !== id)
  }
}

watch(
  () => props.initialValues,
  (values) => {
    form.setValues(
      {
        name: values.name || '',
        type: values.type || 'support',
        description: values.description || '',
        expectation: values.expectation || '',
        tone: values.tone || 'friendly',
        response_length: values.response_length || 'balanced',
        max_turns: values.max_turns ?? 6,
        fallback_team_id: values.fallback_team_id ? String(values.fallback_team_id) : 'none',
        handoff_enabled: values.handoff_enabled ?? true,
        citations_enabled: values.citations_enabled ?? !props.isEditing,
        languages: [...(values.languages || [])],
        instructions: values.instructions || '',
        guardrails: values.guardrails || '',
        min_confidence: values.min_confidence ?? 0.6,
        low_confidence_action: values.low_confidence_action || 'skip',
        classification_tag: values.classification_tag || '',
        enabled: values.enabled ?? true
      },
      false
    )
    selectedToolIds.value = [...(values.tool_ids || [])]
    categories.value = (values.classification_categories || []).map((category) => ({
      key: category.key || '',
      description: category.description || '',
      team_id: category.team_id || 0,
      sla_policy_id: category.sla_policy_id || 0,
      priority_id: category.priority_id || 0,
      tags: [...(category.tags || [])]
    }))
    avatarFile.value = null
    avatarPreview.value = values.avatar_url || ''
    removeAvatar.value = false
    form.setErrors({})
  },
  { immediate: true, deep: true }
)

onMounted(async () => {
  try {
    const [toolsResp, teamsResp] = await Promise.all([api.getAITools(), api.getTeamsCompact()])
    tools.value = (toolsResp.data.data || []).filter((tool) => tool.enabled)
    teams.value = teamsResp.data.data || []
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
})

const onSubmit = form.handleSubmit(async (values) => {
  try {
    if (values.type === 'classification') {
      if (!values.instructions.trim()) {
        emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
          variant: 'destructive',
          description: t('validation.classificationInstructionsRequired')
        })
        return
      }
      if (!categories.value.length) {
        emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
          variant: 'destructive',
          description: t('validation.classificationCategoriesRequired')
        })
        return
      }
      if (
        values.low_confidence_action === 'fallback' &&
        (!values.fallback_team_id || values.fallback_team_id === 'none')
      ) {
        emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
          variant: 'destructive',
          description: t('validation.classificationFallbackTeamRequired')
        })
        return
      }
    }
    formLoading.value = true
    const payload = {
      name: values.name,
      type: values.type || 'support',
      classification_categories:
        values.type === 'classification'
          ? categories.value.map((category) => ({
              key: category.key.trim(),
              description: category.description,
              team_id: Number(category.team_id) || 0,
              sla_policy_id: Number(category.sla_policy_id) || 0,
              priority_id: Number(category.priority_id) || 0,
              tags: category.tags || []
            }))
          : [],
      description: values.description || '',
      expectation: values.expectation || '',
      tone: values.tone || 'friendly',
      response_length: values.response_length || 'balanced',
      max_turns: Number(values.max_turns),
      fallback_team_id:
        values.fallback_team_id && values.fallback_team_id !== 'none'
          ? Number(values.fallback_team_id)
          : null,
      handoff_enabled: !!values.handoff_enabled,
      citations_enabled: !!values.citations_enabled,
      languages: values.languages || [],
      instructions: values.instructions || '',
      guardrails: values.guardrails || '',
      min_confidence: values.type === 'classification' ? Number(values.min_confidence) || 0.6 : 0,
      low_confidence_action:
        values.type === 'classification' ? values.low_confidence_action || 'skip' : '',
      classification_tag:
        values.type === 'classification' ? (values.classification_tag || '').trim() : '',
      enabled: !!values.enabled,
      remove_avatar: removeAvatar.value,
      tool_ids: [...selectedToolIds.value]
    }
    const formData = new FormData()
    formData.append('data', JSON.stringify(payload))
    if (avatarFile.value) {
      formData.append('files', avatarFile.value)
    }
    await props.submitForm(formData)
  } finally {
    formLoading.value = false
  }
})
</script>
