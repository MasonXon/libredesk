// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'

const searchContacts = vi.fn()

vi.mock('@/api', () => ({ default: { searchContacts } }))
vi.mock('@main/composables/useEmitter', () => ({ useEmitter: () => ({ emit: vi.fn() }) }))
vi.mock('@main/stores/user', () => ({ useUserStore: () => ({ can: () => true }) }))
vi.mock('@shared-ui/components/ui/tags-input', () => {
  const container = (tag = 'div') => ({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    setup: (props, { slots, attrs }) => () => h(tag, attrs, slots.default?.())
  })
  return {
    TagsInput: {
      props: ['modelValue'],
      emits: ['update:modelValue'],
      setup: (props, { slots, attrs, emit }) => () =>
        h('div', { ...attrs, 'data-testid': 'tags-input' }, [
          h('button', {
            type: 'button',
            'data-testid': 'add-chip',
            onClick: () => emit('update:modelValue', [...props.modelValue, ' third@example.com '])
          }),
          h('button', {
            type: 'button',
            'data-testid': 'remove-chip',
            onClick: () => emit('update:modelValue', props.modelValue.slice(1))
          }),
          slots.default?.()
        ])
    },
    TagsInputInput: {
      setup: (_, { attrs }) => () => h('input', attrs)
    },
    TagsInputItem: {
      props: ['value'],
      setup: (props, { attrs }) => () => h('div', attrs, h('span', props.value))
    },
    TagsInputItemDelete: container('button'),
    TagsInputItemText: container('span')
  }
})

const { default: EmailRecipientInput } = await import('./EmailRecipientInput.vue')

let app
let root

function mountRecipientInput(modelValue) {
  const value = ref(modelValue)
  const wrapper = {
    get modelValue() {
      return value.value
    },
    emitted: []
  }
  wrapper.setModelValue = (newValue) => {
    value.value = newValue
  }
  app = createApp({
    setup: () => {
      const update = (newValue) => {
        value.value = newValue
        wrapper.emitted.push(newValue)
      }
      return () =>
        h(EmailRecipientInput, {
          modelValue: value.value,
          'onUpdate:modelValue': update
        })
    }
  })
  root = document.createElement('div')
  document.body.append(root)
  app.mount(root)
  return wrapper
}

const input = () => root.querySelector('input')
const click = (testId) => root.querySelector(`[data-testid="${testId}"]`).click()

beforeEach(() => {
  vi.useFakeTimers()
  searchContacts.mockReset()
})

afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.useRealTimers()
})

describe('EmailRecipientInput', () => {
  it('renders comma-separated addresses as chips', () => {
    mountRecipientInput(' one@example.com, two@example.com ')

    expect(root.querySelectorAll('span').length).toBe(2)
    const chips = [...root.querySelectorAll('span')].map((chip) => chip.textContent)
    expect(chips).toEqual(['one@example.com', 'two@example.com'])
  })

  it('normalizes addresses after adding and removing chips', async () => {
    const wrapper = mountRecipientInput('first@example.com, second@example.com')

    click('add-chip')
    await nextTick()

    expect(wrapper.modelValue).toBe('first@example.com, second@example.com, third@example.com')
    expect(wrapper.emitted.at(-1)).toBe('first@example.com, second@example.com, third@example.com')

    click('remove-chip')
    await nextTick()

    expect(wrapper.modelValue).toBe('second@example.com, third@example.com')
  })

  it('commits a pasted comma-separated list as distinct chips', async () => {
    const wrapper = mountRecipientInput('')

    input().value = 'one@example.com,two@example.com'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await input().dispatchEvent(new Event('blur', { bubbles: true }))

    expect(wrapper.modelValue).toBe('one@example.com, two@example.com')
  })

  it('replaces the current draft token when a contact is selected', async () => {
    const wrapper = mountRecipientInput('first@example.com')
    searchContacts.mockResolvedValueOnce({
      data: {
        data: [{ id: 1, first_name: 'Ada', last_name: 'Lovelace', email: 'ada@example.com' }]
      }
    })

    input().value = 'ada'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    await nextTick()

    root.querySelectorAll('li')[0].click()
    await nextTick()

    expect(searchContacts).toHaveBeenCalledWith({ query: 'ada' })
    expect(wrapper.modelValue).toBe('first@example.com, ada@example.com')
    expect(root.querySelectorAll('li')).toHaveLength(0)
    expect(input().value).toBe('')
  })

  it('does not commit the draft while a suggestion is being clicked', async () => {
    const wrapper = mountRecipientInput('first@example.com')
    searchContacts.mockResolvedValueOnce({
      data: {
        data: [{ id: 1, first_name: 'Ada', last_name: 'Lovelace', email: 'ada@example.com' }]
      }
    })

    input().value = 'ada'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    await nextTick()

    root.querySelectorAll('li')[0].dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    input().dispatchEvent(new Event('blur', { bubbles: true }))
    expect(wrapper.modelValue).toBe('first@example.com')

    root.querySelectorAll('li')[0].click()
    await nextTick()

    expect(wrapper.modelValue).toBe('first@example.com, ada@example.com')
  })

  it('keeps the draft when Escape closes suggestions', async () => {
    const wrapper = mountRecipientInput('first@example.com')
    searchContacts.mockResolvedValueOnce({
      data: {
        data: [{ id: 1, first_name: 'Ada', last_name: 'Lovelace', email: 'ada@example.com' }]
      }
    })

    input().value = 'ada'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    await nextTick()

    const escape = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    input().dispatchEvent(escape)
    await nextTick()

    expect(escape.defaultPrevented).toBe(false)
    expect(root.querySelectorAll('li')).toHaveLength(0)
    expect(wrapper.modelValue).toBe('first@example.com')
    expect(input().value).toBe('ada')
  })

  it('commits the draft when blur happens before the search returns', async () => {
    const wrapper = mountRecipientInput('first@example.com')
    const pending = {}
    pending.promise = new Promise((resolve) => {
      pending.resolve = resolve
    })
    searchContacts.mockReturnValueOnce(pending.promise)

    input().value = 'ada'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    input().dispatchEvent(new Event('blur', { bubbles: true }))
    await nextTick()

    expect(wrapper.modelValue).toBe('first@example.com, ada')

    await vi.advanceTimersByTimeAsync(300)
    pending.resolve({
      data: {
        data: [{ id: 1, first_name: 'Ada', last_name: 'Lovelace', email: 'ada@example.com' }]
      }
    })
    await nextTick()

    expect(root.querySelectorAll('li')).toHaveLength(0)
    expect(wrapper.modelValue).toBe('first@example.com, ada')
  })

  it('clears the draft and suggestions when the parent changes the model', async () => {
    const wrapper = mountRecipientInput('first@example.com')
    searchContacts.mockResolvedValueOnce({
      data: {
        data: [{ id: 1, first_name: 'Ada', last_name: 'Lovelace', email: 'ada@example.com' }]
      }
    })

    input().value = 'ada'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    await nextTick()
    expect(root.querySelectorAll('li')).toHaveLength(1)

    wrapper.setModelValue('second@example.com')
    await nextTick()

    expect(input().value).toBe('')
    expect(root.querySelectorAll('li')).toHaveLength(0)
  })

  it('selects a highlighted contact with the arrow keys and Enter', async () => {
    const wrapper = mountRecipientInput('first@example.com')
    searchContacts.mockResolvedValueOnce({
      data: {
        data: [{ id: 1, first_name: 'Grace', last_name: 'Hopper', email: 'grace@example.com' }]
      }
    })

    input().value = 'gra'
    input().dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    await nextTick()

    input().dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    await nextTick()
    input().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await nextTick()

    expect(wrapper.modelValue).toBe('first@example.com, grace@example.com')
  })
})
