// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive } from 'vue'

const { api, emitter, assistantForm, store, routerPush } = vi.hoisted(() => ({
  api: {
    getAIAssistant: vi.fn(),
    getAIAssistantStats: vi.fn(),
    updateAIAssistant: vi.fn(),
    createAIAssistant: vi.fn(),
    getAITools: vi.fn(),
    getTeamsCompact: vi.fn(),
    previewAIAssistant: vi.fn(),
    classifyPreviewAIAssistant: vi.fn()
  },
  emitter: { emit: vi.fn() },
  assistantForm: { props: null },
  store: { invalidate: vi.fn() },
  routerPush: vi.fn()
}))

vi.mock('@/api', () => ({ default: api }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key, params) => (params?.days ? `${params.days} days` : key)
  })
}))
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush })
}))
vi.mock('@/composables/useEmitter.js', () => ({ useEmitter: () => emitter }))
vi.mock('@shared-ui/utils/http.js', () => ({
  handleHTTPError: (error) => ({ message: error?.message || 'error' })
}))
vi.mock('@/stores/aiAssistant', () => ({
  useAIAssistantStore: () => store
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
      props: ['loading'],
      setup: (props, { slots }) =>
        () => h('div', { 'data-loading': String(props.loading) }, slots.default?.())
    }
  }
})
vi.mock('@main/layouts/admin/AdminToolbar.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots }) => () => h('div', [slots.left?.(), slots.default?.()])
    }
  }
})
vi.mock('@shared-ui/components/ui/breadcrumb', async () => {
  const { h } = await import('vue')
  return {
    CustomBreadcrumb: { setup: () => () => h('nav') }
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
vi.mock('@shared-ui/components/ui/textarea/index.js', async () => {
  const { h } = await import('vue')
  return {
    Textarea: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { attrs, emit }) => () =>
        h('textarea', {
          ...attrs,
          value: props.modelValue,
          onInput: (event) => emit('update:modelValue', event.target.value)
        })
    }
  }
})
vi.mock('@shared-ui/components/ui/card', async () => {
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Card: container(),
    CardHeader: container(),
    CardTitle: container('h3'),
    CardContent: container()
  }
})
vi.mock('@shared-ui/components/ui/tabs', async () => {
  const { computed, h, inject, provide } = await import('vue')
  return {
    Tabs: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { attrs, emit, slots }) => {
        provide('tabsContext', {
          active: computed(() => props.modelValue),
          select: (value) => emit('update:modelValue', value)
        })
        return () => h('div', attrs, slots.default?.())
      }
    },
    TabsList: {
      setup: (_, { attrs, slots }) => () => h('div', attrs, slots.default?.())
    },
    TabsTrigger: {
      props: ['value'],
      setup: (props, { attrs, slots }) => {
        const tabs = inject('tabsContext')
        return () =>
          h(
            'button',
            {
              ...attrs,
              type: 'button',
              onClick: () => tabs.select(props.value)
            },
            slots.default?.()
          )
      }
    },
    TabsContent: {
      props: ['value'],
      setup: (props, { slots }) => {
        const tabs = inject('tabsContext')
        return () => (tabs.active.value === props.value ? h('div', slots.default?.()) : null)
      }
    }
  }
})
vi.mock('@/features/admin/ai/AssistantForm.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      props: ['initialValues', 'isEditing', 'submitForm'],
      setup(props) {
        assistantForm.props = props
        return () => h('div', { 'data-testid': 'assistant-form' })
      }
    }
  }
})

import CreateOrEditAssistant from './CreateOrEditAssistant.vue'

let app
let host

const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}

const statsResponse = (conversations) => ({
  data: { data: { conversations, replies: 1 } }
})

const buttonByText = (text) =>
  [...host.querySelectorAll('button')].find((button) => button.textContent.trim() === text)

const hasTab = (key) =>
  [...host.querySelectorAll('button')].some((button) => button.textContent.trim() === key)

const mountAssistant = async ({ id, state } = {}) => {
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    render: () => h(CreateOrEditAssistant, { id: state ? state.id : id })
  })
  app.mount(host)
  await settle()
}

beforeEach(() => {
  vi.resetAllMocks()
  assistantForm.props = null
  api.getAIAssistant.mockImplementation(async (id) => ({
    data: {
      data: { id, name: id, type: id.startsWith('classify') ? 'classification' : 'support' }
    }
  }))
  api.getAIAssistantStats.mockResolvedValue(statsResponse(12))
  api.updateAIAssistant.mockResolvedValue({})
  api.createAIAssistant.mockResolvedValue({})
  api.getAITools.mockResolvedValue({ data: { data: [] } })
  api.getTeamsCompact.mockResolvedValue({ data: { data: [] } })
  api.previewAIAssistant.mockResolvedValue({ data: { data: { reply: 'ok', sources: [] } } })
  api.classifyPreviewAIAssistant.mockResolvedValue({
    data: { data: { team_name: 'Support', matched: true } }
  })
})

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

describe('AI assistant edit view tabs', () => {
  it('hides the performance tab for classification assistants without fetching stats', async () => {
    await mountAssistant({ id: 'classify-1' })

    expect(api.getAIAssistant).toHaveBeenCalledWith('classify-1')
    expect(hasTab('admin.ai.assistant.tabs.settings')).toBe(true)
    expect(hasTab('admin.ai.assistant.tabs.test')).toBe(true)
    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(false)
    expect(api.getAIAssistantStats).not.toHaveBeenCalled()
    expect(host.querySelector('[data-testid="assistant-form"]')).not.toBeNull()
  })

  it('shows the performance tab for support assistants and loads stats per range', async () => {
    await mountAssistant({ id: 'support-1' })

    expect(hasTab('admin.ai.assistant.tabs.settings')).toBe(true)
    expect(hasTab('admin.ai.assistant.tabs.test')).toBe(true)
    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(true)
    expect(api.getAIAssistantStats).toHaveBeenCalledTimes(1)
    expect(api.getAIAssistantStats).toHaveBeenCalledWith('support-1', 30)
    expect(host.textContent).not.toContain('admin.ai.assistant.stats.title')

    buttonByText('admin.ai.assistant.tabs.performance').click()
    await settle()

    expect(host.textContent).toContain('admin.ai.assistant.stats.title')
    expect(host.textContent).toContain('12')

    api.getAIAssistantStats.mockResolvedValueOnce(statsResponse(34))
    buttonByText('7 days').click()
    await settle()

    expect(api.getAIAssistantStats).toHaveBeenLastCalledWith('support-1', 7)
    expect(host.textContent).toContain('34')
  })

  it('hides the performance tab until a support assistant finishes loading', async () => {
    let resolveAssistant
    api.getAIAssistant.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveAssistant = resolve
        })
    )
    await mountAssistant({ id: 'support-1' })

    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(false)
    expect(api.getAIAssistantStats).not.toHaveBeenCalled()

    resolveAssistant({ data: { data: { id: 'support-1', name: 'support-1', type: 'support' } } })
    await settle()

    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(true)
    expect(api.getAIAssistantStats).toHaveBeenCalledTimes(1)
    expect(api.getAIAssistantStats).toHaveBeenCalledWith('support-1', 30)
  })

  it('clears loading and ignores the stale response when switching to create mid-load', async () => {
    let resolveAssistant
    api.getAIAssistant.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveAssistant = resolve
        })
    )
    const state = reactive({ id: 'support-1' })
    await mountAssistant({ state })

    expect(host.querySelector('[data-loading]').dataset.loading).toBe('true')

    state.id = undefined
    await settle()
    expect(host.querySelector('[data-loading]').dataset.loading).toBe('false')

    resolveAssistant({ data: { data: { id: 'support-1', name: 'support-1', type: 'support' } } })
    await settle()

    expect(assistantForm.props.initialValues).toEqual({})
    expect(host.querySelector('[data-loading]').dataset.loading).toBe('false')
  })

  it('does not render tabs or fetch an assistant when creating', async () => {
    await mountAssistant()

    expect(host.querySelector('[data-testid="assistant-form"]')).not.toBeNull()
    expect(hasTab('admin.ai.assistant.tabs.settings')).toBe(false)
    expect(hasTab('admin.ai.assistant.tabs.test')).toBe(false)
    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(false)
    expect(api.getAIAssistant).not.toHaveBeenCalled()
    expect(api.getAIAssistantStats).not.toHaveBeenCalled()
  })

  it('hides the performance tab and returns to settings when the id switches to a classification assistant', async () => {
    const state = reactive({ id: 'support-1' })
    await mountAssistant({ state })

    buttonByText('admin.ai.assistant.tabs.performance').click()
    await settle()
    expect(host.textContent).toContain('12')

    state.id = 'classify-2'
    await settle()

    expect(api.getAIAssistant).toHaveBeenLastCalledWith('classify-2')
    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(false)
    expect(host.textContent).not.toContain('admin.ai.assistant.stats.title')
    expect(host.querySelector('[data-testid="assistant-form"]')).not.toBeNull()
    expect(api.getAIAssistantStats).toHaveBeenCalledTimes(1)
    expect(api.getAIAssistantStats).toHaveBeenCalledWith('support-1', 30)
  })

  it('shows the performance tab and loads stats when the id switches to a support assistant', async () => {
    const state = reactive({ id: 'classify-2' })
    await mountAssistant({ state })

    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(false)
    expect(api.getAIAssistantStats).not.toHaveBeenCalled()

    state.id = 'support-3'
    await settle()

    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(true)
    expect(api.getAIAssistantStats).toHaveBeenCalledTimes(1)
    expect(api.getAIAssistantStats).toHaveBeenCalledWith('support-3', 30)

    buttonByText('admin.ai.assistant.tabs.performance').click()
    await settle()
    expect(host.textContent).toContain('admin.ai.assistant.stats.title')
    expect(host.textContent).toContain('12')
  })

  it('removes the performance tab and clears stats when a support assistant is saved as classification', async () => {
    await mountAssistant({ id: 'support-1' })

    buttonByText('admin.ai.assistant.tabs.performance').click()
    await settle()
    expect(host.textContent).toContain('12')

    buttonByText('admin.ai.assistant.tabs.settings').click()
    await settle()

    api.updateAIAssistant.mockResolvedValueOnce({
      data: {
        data: { id: 'support-1', type: 'classification', avatar_url: '/uploads/avatar-new.png' }
      }
    })
    const classificationForm = new FormData()
    classificationForm.append('data', JSON.stringify({ type: 'classification' }))
    await assistantForm.props.submitForm(classificationForm)
    await settle()

    expect(assistantForm.props.initialValues.avatar_url).toBe('/uploads/avatar-new.png')
    expect(hasTab('admin.ai.assistant.tabs.performance')).toBe(false)
    expect(host.textContent).not.toContain('admin.ai.assistant.stats.title')
    expect(host.querySelector('[data-testid="assistant-form"]')).not.toBeNull()
    expect(api.getAIAssistantStats).toHaveBeenCalledTimes(1)

    let resolveStats
    api.getAIAssistantStats.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveStats = resolve
        })
    )
    api.updateAIAssistant.mockResolvedValueOnce({
      data: { data: { id: 'support-1', type: 'support', avatar_url: '/uploads/avatar-new.png' } }
    })
    const supportForm = new FormData()
    supportForm.append('data', JSON.stringify({ type: 'support' }))
    await assistantForm.props.submitForm(supportForm)
    await settle()

    buttonByText('admin.ai.assistant.tabs.performance').click()
    await settle()
    expect(host.textContent).not.toContain('12')

    resolveStats(statsResponse(34))
    await settle()
    expect(host.textContent).toContain('34')
  })

  it('keeps the classification preview on the test tab', async () => {
    await mountAssistant({ id: 'classify-1' })

    buttonByText('admin.ai.assistant.tabs.test').click()
    await settle()

    const textarea = host.querySelector('textarea')
    textarea.value = 'Where is my order?'
    textarea.dispatchEvent(new Event('input'))
    await settle()

    buttonByText('admin.ai.assistant.preview.run').click()
    await settle()

    expect(api.classifyPreviewAIAssistant).toHaveBeenCalledWith('classify-1', {
      message: 'Where is my order?'
    })
    expect(api.previewAIAssistant).not.toHaveBeenCalled()
    expect(host.textContent).toContain('Support')
    expect(host.textContent).toContain('admin.ai.assistant.preview.wouldApply')
  })
})
