// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import GeneralSettingForm from './GeneralSettingForm.vue'

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: {
    'en-US': {
      'admin.general.siteName': 'Site name',
      'admin.general.rootURL': 'Root URL',
      'admin.general.businessHours.placeholder': 'Business hours',
      'admin.general.showConversationSubject': 'Show conversation subject',
      'admin.general.showConversationSubject.description': 'Show the subject.',
      'admin.general.blockAssignAwayReassigning': 'Block away reassignment',
      'admin.general.blockAssignAwayReassigning.description': 'Block it.',
      'admin.general.checkUpdates': 'Check updates',
      'admin.general.checkUpdates.description': 'Check for updates.',
      'admin.general.maxAllowedFileUploadSize': 'Max file size',
      'admin.general.maxAllowedFileUploadSize.description': 'Maximum upload size.',
      'admin.general.allowedFileUploadExtensions': 'Allowed extensions',
      'admin.general.allowedFileUploadExtensions.description': 'Allowed file types.',
      'globals.messages.cancel': 'Cancel',
      'globals.messages.save': 'Save',
      'globals.messages.savedSuccessfully': 'Changes saved'
    }
  }
})

vi.mock('@shared-ui/components/FormGrid.vue', async () => {
  const { h } = await import('vue')
  return {
    default: {
      setup: (_, { slots, attrs }) => () => h('div', attrs, slots.default?.())
    }
  }
})

vi.mock('@shared-ui/components/SwitchField.vue', async () => {
  const { h } = await import('vue')
  return {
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
  }
})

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

vi.mock('@main/api/index.js', () => ({
  default: {
    getAllBusinessHours: vi.fn().mockResolvedValue({ data: { data: [] } })
  }
}))

let app
let submitForm

const mountForm = () => {
  submitForm = vi.fn().mockResolvedValue(undefined)
  const initialValues = ref({})
  app = createApp({
    setup: () => () =>
      h(GeneralSettingForm, {
        initialValues: initialValues.value,
        submitForm,
        availableLanguages: []
      })
  })
  app.use(i18n)
  const root = document.createElement('div')
  app.mount(root)
  return { root, initialValues }
}

const settle = async () => {
  await nextTick()
  await nextTick()
}

const submit = async (root) => {
  root.querySelector('form').dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))
  await vi.waitFor(() => expect(submitForm).toHaveBeenCalled(), { timeout: 1000 })
}

afterEach(() => {
  app?.unmount()
  app = undefined
})

describe('GeneralSettingForm', () => {
  it('syncs initial values that arrive after mount and applies later refreshes', async () => {
    const { root, initialValues } = mountForm()
    await settle()

    initialValues.value = {
      site_name: 'A',
      root_url: 'https://a.example'
    }
    await settle()

    initialValues.value = {
      site_name: 'B',
      root_url: 'https://b.example'
    }
    await vi.waitFor(() =>
      expect(root.querySelector('input[type="text"]').value).toBe('B')
    )
  })

  it('keeps unsaved edits when another card refreshes the initial values', async () => {
    const { root, initialValues } = mountForm()
    await settle()

    initialValues.value = {
      site_name: 'A',
      root_url: 'https://a.example',
      max_file_upload_size: 20
    }
    await settle()

    const siteNameInput = root.querySelector('input[type="text"]')
    siteNameInput.value = 'Local edit'
    siteNameInput.dispatchEvent(new Event('input'))
    await settle()

    initialValues.value = {
      site_name: 'Server refresh',
      root_url: 'https://a.example',
      max_file_upload_size: 20
    }
    await settle()
    await submit(root)

    expect(submitForm.mock.calls[0][0].site_name).toBe('Local edit')
  })
})
