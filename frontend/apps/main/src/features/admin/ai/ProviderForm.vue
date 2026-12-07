<template>
  <form @submit="onSubmit" novalidate class="provider-form space-y-6 w-full">
    <FormField v-slot="{ componentField }" name="name">
      <FormItem>
        <FormLabel>{{ t('globals.terms.name') }}</FormLabel>
        <FormControl>
          <Input
            type="text"
            :placeholder="t('admin.ai.providerNamePlaceholder')"
            v-bind="componentField"
          />
        </FormControl>
        <FormMessage />
      </FormItem>
    </FormField>

    <div class="space-y-2">
      <p class="text-sm font-medium leading-none">{{ t('admin.ai.preset') }}</p>
      <Select v-model="selectedPreset" @update:modelValue="applyPreset">
        <SelectTrigger>
          <SelectValue :placeholder="t('globals.terms.custom')" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="p in presets" :key="p.value" :value="p.value">
            {{ p.label }}
          </SelectItem>
        </SelectContent>
      </Select>
      <p class="ui-description">{{ t('admin.ai.presetHint') }}</p>
    </div>

    <FormField v-slot="{ componentField }" name="base_url">
      <FormItem>
        <FormLabel>{{ t('admin.ai.baseUrl') }}</FormLabel>
        <FormControl>
          <Input type="text" placeholder="https://api.openai.com/v1" v-bind="componentField" />
        </FormControl>
        <FormDescription>{{ t('admin.ai.baseUrlHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-slot="{ componentField }" name="api_key">
      <FormItem>
        <FormLabel>{{ t('globals.terms.apiKey') }}</FormLabel>
        <FormControl>
          <Input
            type="password"
            autocomplete="new-password"
            :placeholder="hasApiKey ? t('admin.ai.apiKeyPlaceholder') : ''"
            v-bind="componentField"
          />
        </FormControl>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-slot="{ componentField }" name="model">
      <FormItem>
        <FormLabel>{{ t('globals.terms.model') }}</FormLabel>
        <div class="flex gap-2">
          <FormControl class="flex-1">
            <Input
              type="text"
              :placeholder="isEmbedding ? 'text-embedding-3-small' : 'gpt-5.4-mini'"
              v-bind="componentField"
            />
          </FormControl>
          <Button
            type="button"
            variant="secondary"
            :disabled="!canFetchModels"
            :isLoading="modelsLoading"
            @click="onFetchModels"
          >
            {{ t('admin.ai.autoFetchModels') }}
          </Button>
        </div>
        <FormDescription v-if="!canFetchModels">
          {{ t('admin.ai.fetchModelsHint') }}
        </FormDescription>
        <ComboBox
          v-if="modelOptions.length"
          v-model="selectedModel"
          :items="modelItems"
          :placeholder="t('admin.ai.modelSelectPlaceholder')"
          class="mt-2"
          @select="onPickModel"
        />
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-if="isCompletion" v-slot="{ handleChange }" name="reasoning_effort">
      <FormItem>
        <FormLabel>{{ t('admin.ai.reasoningEffort') }}</FormLabel>
        <Select :modelValue="reasoningValue" @update:modelValue="(v) => handleChange(v === UNSET ? '' : v)">
          <SelectTrigger>
            <SelectValue :placeholder="t('admin.ai.reasoningDefault')" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem :value="UNSET">{{ t('admin.ai.reasoningDefault') }}</SelectItem>
            <SelectItem v-for="option in reasoningOptions" :key="option" :value="option">
              {{ option }}
            </SelectItem>
          </SelectContent>
        </Select>
        <FormDescription>{{ t('admin.ai.reasoningEffortHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-if="isEmbedding" v-slot="{ componentField }" name="dimensions">
      <FormItem>
        <FormLabel>{{ t('admin.ai.dimensions') }}</FormLabel>
        <FormControl>
          <Input type="number" min="1" step="1" placeholder="1536" v-bind="componentField" />
        </FormControl>
        <FormDescription>{{ t('admin.ai.dimensionsHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-if="isCompletion" v-slot="{ componentField }" name="temperature">
      <FormItem>
        <FormLabel>{{ t('admin.ai.temperature') }}</FormLabel>
        <FormControl>
          <Input type="number" step="0.1" min="0" max="2" v-bind="componentField" />
        </FormControl>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-if="isCompletion" v-slot="{ componentField }" name="max_tokens">
      <FormItem>
        <FormLabel>{{ t('admin.ai.maxTokens') }}</FormLabel>
        <FormControl>
          <Input type="number" min="1" step="1" v-bind="componentField" />
        </FormControl>
        <FormDescription>{{ t('admin.ai.maxTokensHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-if="isCompletion" v-slot="{ componentField }" name="instructions">
      <FormItem>
        <FormLabel>{{ t('admin.ai.instructions') }}</FormLabel>
        <FormControl>
          <Textarea rows="4" v-bind="componentField" />
        </FormControl>
        <FormDescription>{{ t('admin.ai.instructionsHint') }}</FormDescription>
        <FormMessage />
      </FormItem>
    </FormField>

    <FormField v-if="isCompletion" v-slot="{ componentField, handleChange }" name="vision">
      <FormItem>
        <SwitchField
          :title="t('admin.ai.vision')"
          :description="t('admin.ai.visionHint')"
          :checked="componentField.modelValue"
          @update:checked="handleChange"
        />
      </FormItem>
    </FormField>

    <FormField v-if="isNew" v-slot="{ componentField, handleChange }" name="is_default">
      <FormItem>
        <SwitchField
          :title="t('admin.ai.makeDefault')"
          :description="t('admin.ai.makeDefaultHint')"
          :checked="componentField.modelValue"
          @update:checked="handleChange"
        />
      </FormItem>
    </FormField>

    <div class="flex gap-2">
      <Button type="submit" :isLoading="formLoading">{{ t('globals.messages.save') }}</Button>
      <Button type="button" variant="secondary" :isLoading="testLoading" @click="onTest">
        {{ t('admin.ai.testConnection') }}
      </Button>
    </div>
  </form>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import * as z from 'zod'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { Input } from '@shared-ui/components/ui/input/index.js'
import { Textarea } from '@shared-ui/components/ui/textarea/index.js'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import ComboBox from '@shared-ui/components/ui/combobox/ComboBox.vue'
import {
  Select,
  SelectContent,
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

const props = defineProps({
  type: { type: String, required: true },
  // 0 creates a new provider; anything else edits that provider.
  providerId: { type: Number, default: 0 }
})

const emit = defineEmits(['saved'])

const { t } = useI18n()
const emitter = useEmitter()
const formLoading = ref(false)
const testLoading = ref(false)
const modelsLoading = ref(false)
const hasApiKey = ref(false)
const selectedPreset = ref('')
const modelOptions = ref([])

// Radix Select has no empty item value; this sentinel maps to a blank field.
const UNSET = '__unset__'

const isNew = computed(() => props.providerId === 0)
const isCompletion = computed(() => props.type === 'completion')
const isEmbedding = computed(() => props.type === 'embedding')

// Temperature defaults to 0.2 across providers. Max tokens keeps a safe
// starting value; the model list fills the real cap when the provider reports it.
const fieldDefaults = computed(() => ({
  temperature: '0.2',
  maxTokens: isCompletion.value ? '1024' : '',
  dimensions: isEmbedding.value ? '1536' : ''
}))

// OpenAI-compatible provider presets: pre-fill base URL + model (+ dims for embedding).
const completionPresets = [
  {
    value: 'openai',
    label: 'OpenAI',
    base_url: 'https://api.openai.com/v1',
    model: 'gpt-5.4-mini'
  },
  {
    value: 'anthropic',
    label: 'Anthropic (Claude)',
    base_url: 'https://api.anthropic.com/v1',
    model: 'claude-sonnet-4-6'
  },
  {
    value: 'openrouter',
    label: 'OpenRouter',
    base_url: 'https://openrouter.ai/api/v1',
    model: 'openai/gpt-5.4-mini'
  },
  {
    value: 'groq',
    label: 'Groq',
    base_url: 'https://api.groq.com/openai/v1',
    model: 'openai/gpt-oss-120b'
  },
  {
    value: 'together',
    label: 'Together AI',
    base_url: 'https://api.together.ai/v1',
    model: 'meta-llama/Llama-3.3-70B-Instruct-Turbo'
  },
  {
    value: 'ollama',
    label: 'Ollama (local)',
    base_url: 'http://localhost:11434/v1',
    model: 'llama3.1'
  }
]
const embeddingPresets = [
  {
    value: 'openai-small',
    label: 'OpenAI text-embedding-3-small',
    base_url: 'https://api.openai.com/v1',
    model: 'text-embedding-3-small',
    dimensions: '1536'
  },
  {
    value: 'openai-large',
    label: 'OpenAI text-embedding-3-large',
    base_url: 'https://api.openai.com/v1',
    model: 'text-embedding-3-large',
    dimensions: '3072'
  },
  {
    value: 'ollama',
    label: 'Ollama (local)',
    base_url: 'http://localhost:11434/v1',
    model: 'nomic-embed-text',
    dimensions: '768'
  }
]

const presets = computed(() => (isEmbedding.value ? embeddingPresets : completionPresets))

const applyPreset = (value) => {
  const preset = presets.value.find((p) => p.value === value)
  if (!preset) return
  form.setFieldValue('base_url', preset.base_url)
  form.setFieldValue('model', preset.model)
  modelOptions.value = []
  if (isEmbedding.value && preset.dimensions != null) {
    form.setFieldValue('dimensions', preset.dimensions)
  }
}

// Numeric fields stay string-or-number (what the input emits); blank = not set.
const numberField = () => z.union([z.string(), z.number()]).optional()
const isBlank = (v) => v === '' || v == null
const inRange = (v, min, max) => {
  const n = Number(v)
  return !Number.isNaN(n) && n >= min && n <= max
}
const isPositiveInt = (v) => {
  const n = Number(v)
  return Number.isInteger(n) && n >= 1
}

const form = useForm({
  validationSchema: toTypedSchema(
    z.object({
      name: z
        .string({ required_error: t('globals.messages.required') })
        .trim()
        .min(1, {
          message: t('globals.messages.required')
        }),
      model: z.string({ required_error: t('globals.messages.required') }).min(1, {
        message: t('globals.messages.required')
      }),
      base_url: z.string().optional(),
      api_key: z.string().optional(),
      instructions: z.string().optional(),
      reasoning_effort: z.string().optional(),
      temperature: numberField().refine((v) => isBlank(v) || inRange(v, 0, 2), {
        message: t('admin.ai.temperatureRange')
      }),
      max_tokens: numberField().refine((v) => isBlank(v) || isPositiveInt(v), {
        message: t('admin.ai.positiveNumber')
      }),
      dimensions: numberField().refine((v) => isBlank(v) || isPositiveInt(v), {
        message: t('admin.ai.positiveNumber')
      }),
      vision: z.boolean().optional(),
      is_default: z.boolean().optional()
    })
  ),
  initialValues: {
    name: '',
    model: '',
    base_url: '',
    api_key: '',
    instructions: '',
    reasoning_effort: '',
    temperature: fieldDefaults.value.temperature,
    max_tokens: fieldDefaults.value.maxTokens,
    dimensions: fieldDefaults.value.dimensions,
    vision: false,
    is_default: false
  }
})

const fillForm = (provider) => {
  const cfg = provider.config || {}
  const configured = !!(cfg.model || cfg.base_url || provider.has_api_key)
  const seed = configured ? { maxTokens: '', dimensions: '' } : fieldDefaults.value
  // Pass false so loading an unconfigured provider doesn't flash "Required" before the admin has typed anything.
  form.setValues(
    {
      name: provider.name || '',
      model: cfg.model || '',
      base_url: cfg.base_url || '',
      api_key: cfg.api_key || '',
      instructions: cfg.instructions || '',
      reasoning_effort: cfg.reasoning_effort || '',
      temperature:
        cfg.temperature != null ? String(cfg.temperature) : fieldDefaults.value.temperature,
      max_tokens: cfg.max_tokens ? String(cfg.max_tokens) : seed.maxTokens,
      dimensions: cfg.dimensions ? String(cfg.dimensions) : seed.dimensions,
      vision: !!cfg.vision,
      is_default: !!provider.is_default
    },
    false
  )
  hasApiKey.value = !!provider.has_api_key
  modelOptions.value = []
}

// Fetching needs a URL and a key; an edited provider may reuse its stored key.
const canFetchModels = computed(() => {
  const url = (form.values.base_url || '').trim()
  const key = (form.values.api_key || '').trim()
  return url !== '' && (key !== '' || hasApiKey.value)
})

const reasoningOptions = computed(() => {
  const options = ['none', 'low', 'medium', 'high']
  const current = form.values.reasoning_effort
  return current && !options.includes(current) ? [current, ...options] : options
})

const reasoningValue = computed(() => form.values.reasoning_effort || UNSET)

const modelItems = computed(() => modelOptions.value.map((m) => ({ value: m.id, label: m.id })))
const selectedModel = computed({
  get: () => form.values.model,
  set: (value) => form.setFieldValue('model', value)
})

const showToast = (description, variant) => {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, { description, variant })
}

const onFetchModels = async () => {
  if (!canFetchModels.value) return
  try {
    modelsLoading.value = true
    const resp = await api.listAIModels({
      provider_id: props.providerId,
      type: props.type,
      config: {
        base_url: form.values.base_url || '',
        api_key: form.values.api_key || ''
      }
    })
    modelOptions.value = resp.data.data || []
    if (modelOptions.value.length === 0) {
      showToast(t('admin.ai.modelsEmpty'))
    }
    // Fill the output cap as soon as the catalog names the current model.
    const current = modelOptions.value.find((m) => m.id === form.values.model)
    if (current && current.max_tokens > 0) {
      form.setFieldValue('max_tokens', String(current.max_tokens))
    }
  } catch (error) {
    showToast(handleHTTPError(error).message, 'destructive')
  } finally {
    modelsLoading.value = false
  }
}

const onPickModel = (item) => {
  const modelId = item?.value ?? item
  form.setFieldValue('model', modelId)
  const picked = modelOptions.value.find((m) => m.id === modelId)
  if (picked && picked.max_tokens > 0) {
    form.setFieldValue('max_tokens', String(picked.max_tokens))
  }
}

// A different endpoint invalidates the fetched catalog.
watch(
  () => form.values.base_url,
  () => {
    if (modelOptions.value.length) modelOptions.value = []
  }
)

onMounted(async () => {
  try {
    if (isNew.value) {
      // A type with no provider yet gets this one as its default; otherwise the
      // admin has to opt in, so creating a provider never silently changes the
      // one in use.
      const resp = await api.getAIProviders(props.type)
      form.setFieldValue('is_default', (resp.data.data || []).length === 0)
      return
    }
    const resp = await api.getAIProvider(props.providerId)
    fillForm(resp.data.data || {})
  } catch (error) {
    showToast(handleHTTPError(error).message, 'destructive')
  }
})

const buildPayload = (values) => {
  const payload = {
    model: values.model,
    base_url: values.base_url || ''
  }
  payload.api_key = values.api_key || ''
  if (isCompletion.value) {
    payload.instructions = values.instructions || ''
    payload.vision = !!values.vision
    payload.reasoning_effort = (values.reasoning_effort || '').trim()
    if (values.temperature !== '' && values.temperature != null)
      payload.temperature = Number(values.temperature)
    if (values.max_tokens !== '' && values.max_tokens != null)
      payload.max_tokens = Number(values.max_tokens)
  }
  if (isEmbedding.value) {
    if (values.dimensions !== '' && values.dimensions != null)
      payload.dimensions = Number(values.dimensions)
  }
  return payload
}

const onTest = async () => {
  const { valid } = await form.validate()
  if (!valid) return
  try {
    testLoading.value = true
    const payload = buildPayload(form.values)
    if (isNew.value) {
      await api.testAIConfig(props.type, payload)
    } else {
      await api.testAIProvider(props.providerId, payload)
    }
    showToast(t('admin.ai.testSuccess'))
  } catch (error) {
    showToast(handleHTTPError(error).message, 'destructive')
  } finally {
    testLoading.value = false
  }
}

const onSubmit = form.handleSubmit(async (values) => {
  try {
    formLoading.value = true
    const body = {
      name: values.name,
      type: props.type,
      config: buildPayload(values),
      is_default: !!values.is_default
    }
    if (isNew.value) {
      await api.createAIProvider(body)
    } else {
      await api.updateAIProvider(props.providerId, body)
    }
    showToast(t('globals.messages.savedSuccessfully'))
    emit('saved')
  } catch (error) {
    showToast(handleHTTPError(error).message, 'destructive')
  } finally {
    formLoading.value = false
  }
})
</script>

<style scoped>
.provider-form {
  container-type: inline-size;
}
</style>
