// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'

const {
  getAIProviders,
  createAIProvider,
  setDefaultAIProvider,
  deleteAIProvider,
  emitter,
  formState,
  alertOpenKey,
  makeContainers
} = vi.hoisted(() => ({
  getAIProviders: vi.fn(),
  createAIProvider: vi.fn().mockResolvedValue({}),
  setDefaultAIProvider: vi.fn().mockResolvedValue({}),
  deleteAIProvider: vi.fn().mockResolvedValue({}),
  emitter: { emit: vi.fn(), on: vi.fn(), off: vi.fn() },
  formState: {
    values: {},
    setFieldValue: vi.fn(),
    setValues: vi.fn(),
    validate: vi.fn().mockResolvedValue({ valid: true }),
    submit: null
  },
  alertOpenKey: Symbol('alertOpen'),
  makeContainers: async (names) => {
    const { h } = await import('vue')
    const container = (tag = 'div') => ({
      setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
    })
    return Object.fromEntries(names.map(([name, tag]) => [name, container(tag)]))
  }
}))

vi.mock('@/api', () => ({
  default: {
    getAIProviders,
    getAIProvider: vi.fn(),
    createAIProvider,
    updateAIProvider: vi.fn(),
    deleteAIProvider,
    setDefaultAIProvider,
    testAIProvider: vi.fn(),
    testAIConfig: vi.fn()
  }
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key) => key }) }))
vi.mock('@/composables/useEmitter', () => ({ useEmitter: () => emitter }))
vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error?.message || 'error' })
}))
vi.mock('vee-validate', async (importOriginal) => ({
  ...(await importOriginal()),
  useForm: () => ({
    values: formState.values,
    setFieldValue: formState.setFieldValue,
    setValues: formState.setValues,
    validate: formState.validate,
    handleSubmit: (callback) => {
      formState.submit = callback
      return (event) => event?.preventDefault?.()
    }
  })
}))

vi.mock('@/layouts/admin/AdminSplitLayout.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots }) => () => h('div', [slots.content?.(), slots.help?.()])
    }
  }
})
vi.mock('@main/components/layout/LoadingOverlay.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots }) => () => h('div', slots.default?.())
    }
  }
})

vi.mock('@shared-ui/components/ui/button', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      setup: (_, { slots, attrs }) => () => h('button', attrs, slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/button/index.js', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      setup: (_, { slots, attrs }) => () => h('button', attrs, slots.default?.())
    }
  }
})
vi.mock('@shared-ui/components/ui/badge', () =>
  makeContainers([['Badge', 'span']])
)
vi.mock('@shared-ui/components/ui/card', () =>
  makeContainers([['Card'], ['CardHeader'], ['CardTitle', 'h3'], ['CardDescription'], ['CardContent']])
)
vi.mock('@shared-ui/components/ui/table', () =>
  makeContainers([
    ['Table', 'table'],
    ['TableHeader', 'thead'],
    ['TableBody', 'tbody'],
    ['TableRow', 'tr'],
    ['TableHead', 'th'],
    ['TableCell', 'td']
  ])
)
vi.mock('@shared-ui/components/ui/dialog', () =>
  makeContainers([['Dialog'], ['DialogContent'], ['DialogHeader'], ['DialogTitle', 'h2']])
)
vi.mock('@shared-ui/components/FormGrid.vue', () => makeContainers([['default']]))
vi.mock('@shared-ui/components/ui/input/index.js', async () => {
  const { h } = await import('vue')
  return {
    Input: {
      setup: (_, { attrs }) => () => h('input', attrs)
    }
  }
})
vi.mock('@shared-ui/components/ui/textarea/index.js', async () => {
  const { h } = await import('vue')
  return {
    Textarea: {
      setup: (_, { attrs }) => () => h('textarea', attrs)
    }
  }
})
vi.mock('@shared-ui/components/ui/select/index.js', async () => {
  const { h } = await import('vue')
  const container = (tag) => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: container('div'),
    SelectTrigger: container('button'),
    SelectValue: container('span'),
    SelectContent: container('div'),
    SelectItem: container('div')
  }
})
vi.mock('@shared-ui/components/SwitchField.vue', () => makeContainers([['default']]))
vi.mock('@shared-ui/components/ui/form/index.js', async () => {
  const { h } = await import('vue')
  const componentField = { modelValue: '', 'onUpdate:modelValue': () => {} }
  return {
    FormField: {
      setup: (_, { slots }) => () =>
        slots.default?.({ componentField, handleChange: () => {} })
    },
    FormItem: {
      setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
    },
    FormLabel: {
      setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
    },
    FormControl: {
      setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
    },
    FormDescription: {
      setup: (_, { slots, attrs }) => () => h('p', attrs, slots.default?.())
    },
    FormMessage: {
      setup: () => () => null
    }
  }
})

vi.mock('@main/components/datatable/DataTableActionTrigger.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { attrs }) => () => h('button', attrs, 'actions')
    }
  }
})
vi.mock('@shared-ui/components/ui/dropdown-menu', async () => {
  const { h } = await import('vue')
  const container = (tag) => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    DropdownMenu: container('div'),
    DropdownMenuContent: container('div'),
    DropdownMenuItem: container('button'),
    DropdownMenuSeparator: { setup: () => () => null }
  }
})
vi.mock('@shared-ui/components/ui/alert-dialog', async () => {
  const { computed, h, inject, provide } = await import('vue')
  const container = (tag) => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    AlertDialog: {
      props: { open: Boolean },
      emits: ['update:open'],
      setup(props, { slots }) {
        provide(alertOpenKey, computed(() => props.open))
        return () => h('div', slots.default?.())
      }
    },
    AlertDialogContent: {
      setup(_, { slots }) {
        const open = inject(alertOpenKey)
        return () => (open?.value ? h('div', slots.default?.()) : null)
      }
    },
    AlertDialogHeader: container('div'),
    AlertDialogTitle: container('h2'),
    AlertDialogDescription: container('p'),
    AlertDialogFooter: container('div'),
    AlertDialogCancel: container('button'),
    AlertDialogAction: {
      setup: (_, { slots, attrs }) => () =>
        h('button', { ...attrs, 'data-alert-action': '' }, slots.default?.())
    }
  }
})

import AIProviders from './AIProviders.vue'

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const completionProvider = {
  id: 1,
  name: 'Primary completion',
  type: 'completion',
  is_default: true,
  config: { model: 'gpt-5' }
}
const embeddingProvider = {
  id: 2,
  name: 'Vector embedding',
  type: 'embedding',
  is_default: false,
  config: { model: 'text-embedding-3-small' }
}

const mount = async () => {
  getAIProviders.mockImplementation(async (type) => ({
    data: {
      data: type === 'completion' ? [completionProvider] : [embeddingProvider]
    }
  }))
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(AIProviders)
  app.config.globalProperties.$t = (key) => key
  app.mount(host)
  await settle()
}

const buttonsByText = (text) =>
  [...host.querySelectorAll('button')].filter((button) => button.textContent.trim() === text)

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
  vi.clearAllMocks()
  formState.submit = null
})

describe('AI providers admin view', () => {
  it('renders providers grouped by type with their model and default badge', async () => {
    await mount()

    expect(host.textContent).toContain('Primary completion')
    expect(host.textContent).toContain('gpt-5')
    expect(host.textContent).toContain('Vector embedding')
    expect(host.textContent).toContain('text-embedding-3-small')
    expect(host.textContent).toContain('admin.ai.defaultProvider')
  })

  it('creates a provider from the new-provider dialog', async () => {
    await mount()

    buttonsByText('admin.ai.newProvider')[0].click()
    await settle()

    expect(formState.submit).toBeTypeOf('function')
    await formState.submit({
      name: 'New completion',
      model: 'gpt-new',
      base_url: 'https://api.example.com/v1',
      api_key: 'sk-test',
      instructions: '',
      reasoning_effort: 'none',
      temperature: '',
      max_tokens: '1024',
      vision: false,
      is_default: true
    })
    await settle()

    expect(createAIProvider).toHaveBeenCalledWith({
      name: 'New completion',
      type: 'completion',
      is_default: true,
      config: {
        model: 'gpt-new',
        base_url: 'https://api.example.com/v1',
        api_key: 'sk-test',
        instructions: '',
        vision: false,
        reasoning_effort: 'none',
        max_tokens: 1024
      }
    })
  })

  it('sets a provider as the default', async () => {
    await mount()

    buttonsByText('admin.ai.setDefault')[0].click()
    await settle()

    expect(setDefaultAIProvider).toHaveBeenCalledWith(embeddingProvider.id)
  })

  it('deletes a provider after confirmation', async () => {
    await mount()

    buttonsByText('globals.messages.delete')[0].click()
    await settle()

    const confirm = host.querySelector('[data-alert-action]')
    expect(confirm).not.toBeNull()
    confirm.click()
    await settle()

    expect(deleteAIProvider).toHaveBeenCalledWith(completionProvider.id)
  })
})
