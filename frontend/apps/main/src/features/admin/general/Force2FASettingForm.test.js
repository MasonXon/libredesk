// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import Force2FASettingForm from './Force2FASettingForm.vue'
import { toForce2FAOverrides } from './force2fa'

const translations = {
  'admin.general.force2FA.title': 'Forced two-factor authentication',
  'admin.general.force2FA.description': 'Require 2FA.',
  'admin.general.force2FA.enable': 'Require two-factor authentication',
  'admin.general.force2FA.enable.description': 'Enforce 2FA for the selected scope.',
  'admin.general.force2FA.scope': 'Who must use 2FA',
  'admin.general.force2FA.scope.admins': 'Admins only',
  'admin.general.force2FA.scope.admins.description': 'Admins must set up 2FA.',
  'admin.general.force2FA.scope.agents': 'All agents (including Admins)',
  'admin.general.force2FA.scope.agents.description': 'Every agent must set up 2FA.',
  'admin.general.force2FA.scope.all': 'All members',
  'admin.general.force2FA.scope.all.description': 'Every member must set up 2FA.',
  'admin.general.force2FAGraceHours': '2FA grace period (hours)',
  'admin.general.force2FAGraceHours.description': 'Hours before 2FA becomes mandatory.',
  'admin.general.force2FAGraceHours.invalid': 'The 2FA grace period is invalid.',
  'globals.messages.cancel': 'Cancel',
  'globals.messages.save': 'Save',
  'globals.messages.savedSuccessfully': 'Changes saved'
}

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': translations }
})

vi.mock('@shared-ui/components/SwitchField.vue', () => ({
  default: {
    props: ['title', 'description', 'checked'],
    emits: ['update:checked'],
    setup: (props, { emit, attrs }) => () =>
      h('button', {
        ...attrs,
        type: 'button',
        'data-testid': 'switch-toggle',
        'data-checked': String(props.checked),
        onClick: () => emit('update:checked', !props.checked)
      })
  }
}))

vi.mock('@shared-ui/components/ui/form/index.js', async () => {
  const { useField, useFormContext } = await import('vee-validate')
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })

  return {
    FormField: {
      props: ['name'],
      setup: (props, { slots }) => {
        const { value, handleChange, handleBlur, meta } = useField(props.name)
        return () =>
          slots.default?.({
            componentField: {
              modelValue: value.value,
              'onUpdate:modelValue': handleChange,
              onInput: handleChange,
              onChange: handleChange
            },
            field: {
              value: value.value,
              onInput: handleChange,
              onBlur: handleBlur
            },
            value: value.value,
            handleChange,
            handleBlur,
            meta
          })
      }
    },
    FormItem: container(),
    FormLabel: container('label'),
    FormControl: container(),
    FormDescription: container('p'),
    FormMessage: {
      setup: () => {
        const form = useFormContext()
        return () =>
          h('p', { 'data-testid': 'form-errors' }, JSON.stringify(form?.errors?.value || {}))
      }
    }
  }
})

vi.mock('@shared-ui/components/ui/input/index.js', async () => {
  const { h } = await import('vue')
  return {
    Input: {
      props: ['modelValue'],
      setup: (props, { attrs }) => () =>
        h('input', {
          ...attrs,
          value: props.modelValue ?? attrs.value
        })
    }
  }
})

vi.mock('@shared-ui/components/ui/label/index.js', async () => {
  const { h } = await import('vue')
  return {
    Label: {
      setup: (_, { slots, attrs }) => () => h('label', attrs, slots.default?.())
    }
  }
})

vi.mock('@shared-ui/components/ui/radio-group/index.js', async () => {
  const { h, inject, provide } = await import('vue')
  return {
    RadioGroup: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { emit, slots, attrs }) => {
        provide('force-2fa-radio-select', (value) => emit('update:modelValue', value))
        return () =>
          h(
            'div',
            { ...attrs, role: 'radiogroup', 'data-model': String(props.modelValue) },
            slots.default?.()
          )
      }
    },
    RadioGroupItem: {
      props: ['id', 'value'],
      setup: (props) => {
        const select = inject('force-2fa-radio-select')
        return () =>
          h(
            'button',
            {
              type: 'button',
              id: props.id,
              'data-value': props.value,
              onClick: () => select(props.value)
            },
            props.value
          )
      }
    }
  }
})

vi.mock('@shared-ui/components/ui/button/index.js', async () => {
  const { h } = await import('vue')
  return {
    Button: {
      props: ['variant', 'isLoading', 'disabled'],
      setup: (props, { slots, attrs }) => () =>
        h(
          'button',
          {
            ...attrs,
            disabled: props.disabled || props.isLoading
          },
          slots.default?.()
        )
    }
  }
})

vi.mock('@main/api/index.js', () => ({
  default: {
    getAllBusinessHours: vi.fn().mockResolvedValue({ data: { data: [] } })
  }
}))

vi.mock('@shared-ui/components/ui/select/index.js', async () => {
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    Select: container(),
    SelectTrigger: container('button'),
    SelectValue: container('span'),
    SelectContent: container(),
    SelectGroup: container(),
    SelectItem: container()
  }
})

vi.mock('@shared-ui/components/ui/tags-input/index.js', async () => {
  const { h } = await import('vue')
  const container = (tag = 'div') => ({
    setup: (_, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    TagsInput: container(),
    TagsInputInput: container('input'),
    TagsInputItem: container(),
    TagsInputItemDelete: container('button'),
    TagsInputItemText: container('span')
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

vi.mock('@shared-ui/components/ui/combobox/ComboBox.vue', async () => {
  const { h } = await import('vue')
  return { default: { setup: () => () => h('div') } }
})

let app
let submitForm

const mountForm = (initialValues) => {
  submitForm = vi.fn().mockResolvedValue(undefined)
  app = createApp(Force2FASettingForm, { initialValues, submitForm })
  app.use(i18n)
  const root = document.createElement('div')
  app.mount(root)
  return root
}

const mountRefForm = (initialValues) => {
  submitForm = vi.fn().mockResolvedValue(undefined)
  const values = ref(initialValues)
  app = createApp({
    setup: () => () =>
      h(Force2FASettingForm, {
        initialValues: values.value,
        submitForm
      })
  })
  app.use(i18n)
  const root = document.createElement('div')
  app.mount(root)
  return { root, initialValues: values }
}

const settle = async () => {
  await nextTick()
  await nextTick()
}

const submit = async (root) => {
  root.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))
  await vi.waitFor(() => expect(submitForm).toHaveBeenCalled(), { timeout: 1000 })
}

const submitExpectingError = async (root, field) => {
  root.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))
  await vi.waitFor(() => expect(root.textContent).toContain(field), { timeout: 1000 })
}

const clickButton = async (root, label) => {
  const button = [...root.querySelectorAll('button')].find((item) => item.textContent.includes(label))
  button.click()
  await settle()
}

const changeInput = async (root, value) => {
  const input = root.querySelector('input[type="number"]')
  input.value = value
  input.dispatchEvent(new Event('input'))
  await settle()
}

afterEach(() => {
  app?.unmount()
  app = undefined
})

describe('Force2FASettingForm', () => {
  it('hides the scope and grace fields when forced 2FA is off', async () => {
    const root = mountForm({ force_2fa_grace_hours: 12 })
    await settle()

    const options = root.querySelector('[data-testid="force-2fa-scope-options"]')
    expect(options.style.display).toBe('none')
    expect(root.querySelector('[data-testid="switch-toggle"]').dataset.checked).toBe('false')
    expect(root.querySelector('[role="radiogroup"]').getAttribute('aria-label')).toBe(
      'Who must use 2FA'
    )
  })

  it('defaults to admins when enabled from the off state', async () => {
    const root = mountForm({ force_2fa_grace_hours: 12 })
    await settle()

    root.querySelector('[data-testid="switch-toggle"]').click()
    await settle()
    expect(root.querySelector('[role="radiogroup"]').dataset.model).toBe('admins')

    await submit(root)
    expect(submitForm).toHaveBeenCalledWith({
      enabled: true,
      scope: 'admins',
      grace_hours: 12
    })
  })

  it('submits the agents scope with only the agents switch enabled', async () => {
    const root = mountForm({ force_2fa_agents: true, force_2fa_grace_hours: 12 })
    await settle()

    expect(root.querySelector('[data-value="agents"]')).not.toBeNull()
    await submit(root)

    const state = submitForm.mock.calls[0][0]
    expect(state.scope).toBe('agents')
    expect(toForce2FAOverrides(state)).toEqual({
      'app.force_2fa_admins': false,
      'app.force_2fa_agents': true,
      'app.force_2fa_all': false,
      'app.force_2fa_grace_hours': 12
    })
  })

  it('submits the all scope with only the all switch enabled', async () => {
    const root = mountForm({ force_2fa_all: true, force_2fa_grace_hours: 24 })
    await settle()

    root.querySelector('[data-value="all"]').click()
    await settle()
    await submit(root)

    const state = submitForm.mock.calls[0][0]
    expect(state.scope).toBe('all')
    expect(toForce2FAOverrides(state)).toEqual({
      'app.force_2fa_admins': false,
      'app.force_2fa_agents': false,
      'app.force_2fa_all': true,
      'app.force_2fa_grace_hours': 24
    })
  })

  it('blocks submit when the grace period is below 0', async () => {
    const root = mountForm({ force_2fa_admins: true, force_2fa_grace_hours: 12 })
    await settle()

    await changeInput(root, '-1')
    await submitExpectingError(root, 'grace_hours')
    expect(submitForm).not.toHaveBeenCalled()
  })

  it('blocks submit when the grace period is above 720', async () => {
    const root = mountForm({ force_2fa_admins: true, force_2fa_grace_hours: 12 })
    await settle()

    await changeInput(root, '721')
    await submitExpectingError(root, 'grace_hours')
    expect(submitForm).not.toHaveBeenCalled()
  })

  it('blocks submit when the grace period is empty', async () => {
    const root = mountForm({ force_2fa_admins: true, force_2fa_grace_hours: 12 })
    await settle()

    await changeInput(root, '')
    await submitExpectingError(root, 'grace_hours')
    expect(submitForm).not.toHaveBeenCalled()
  })

  it('falls back to the saved grace period when disabling with an invalid hidden value', async () => {
    const root = mountForm({ force_2fa_admins: true, force_2fa_grace_hours: 12 })
    await settle()

    await changeInput(root, '721')
    root.querySelector('[data-testid="switch-toggle"]').click()
    await settle()
    await submit(root)

    expect(submitForm).toHaveBeenCalledWith({
      enabled: false,
      scope: 'admins',
      grace_hours: 12
    })
  })

  it('syncs initial values that arrive after mount and applies later refreshes', async () => {
    const { root, initialValues } = mountRefForm({})
    await settle()

    initialValues.value = {
      force_2fa_agents: true,
      force_2fa_grace_hours: 12
    }
    await settle()

    initialValues.value = {
      force_2fa_all: true,
      force_2fa_grace_hours: 24
    }
    await vi.waitFor(() =>
      expect(root.querySelector('[role="radiogroup"]').dataset.model).toBe('all')
    )

    await submit(root)
    expect(submitForm).toHaveBeenCalledWith({
      enabled: true,
      scope: 'all',
      grace_hours: 24
    })
  })

  it('keeps unsaved edits when another card refreshes the initial values', async () => {
    const { root, initialValues } = mountRefForm({
      force_2fa_admins: true,
      force_2fa_grace_hours: 12
    })
    await settle()

    root.querySelector('[data-value="agents"]').click()
    await settle()
    initialValues.value = {
      force_2fa_all: true,
      force_2fa_grace_hours: 24
    }
    await settle()
    await submit(root)

    expect(submitForm).toHaveBeenCalledWith({
      enabled: true,
      scope: 'agents',
      grace_hours: 12
    })
  })

  it('resets to the initial values', async () => {
    const root = mountForm({ force_2fa_agents: true, force_2fa_grace_hours: 24 })
    await settle()

    root.querySelector('[data-testid="switch-toggle"]').click()
    root.querySelector('[data-value="all"]').click()
    await changeInput(root, '5')
    await clickButton(root, 'Cancel')

    await submit(root)
    expect(submitForm).toHaveBeenCalledWith({
      enabled: true,
      scope: 'agents',
      grace_hours: 24
    })
  })
})
