// @vitest-environment jsdom

import { describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createApp, h, nextTick, ref } from 'vue'
import { TooltipProvider } from '@shared-ui/components/ui/tooltip'
import { createMemoryHistory, createRouter } from 'vue-router'
import ConversationEditor from './ConversationEditor.vue'

const paste = async (element, type, value) => {
  const clipboard = {
    types: [type],
    getData: (requested) => (requested === type ? value : '')
  }
  const event = new Event('paste', { bubbles: true, cancelable: true })
  Object.defineProperty(event, 'clipboardData', { value: clipboard })
  element.dispatchEvent(event)
  await nextTick()
}

const settlePastCompositionFlush = () => new Promise(resolve => setTimeout(resolve, 40))

const mountEditor = async (initialHtml = '') => {
  setActivePinia(createPinia())
  const host = document.createElement('div')
  document.body.append(host)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: { template: '<div />' } }]
  })
  await router.push('/')
  await router.isReady()

  const htmlContent = ref(initialHtml)
  const editorRef = ref(null)
  const EditorHost = {
    setup() {
      return () => h(ConversationEditor, {
        placeholder: '',
        showFormatting: false,
        showAi: false,
        autoFocus: false,
        enableTypingIndicator: false,
        enableFormatting: true,
        enableImages: false,
        htmlContent: htmlContent.value,
        'onUpdate:htmlContent': (value) => { htmlContent.value = value },
        ref: editorRef
      })
    }
  }
  const app = createApp({
    render: () => h(TooltipProvider, () => h(EditorHost))
  })
  app.use(router)
  app.mount(host)
  await nextTick()
  await new Promise(resolve => setTimeout(resolve, 0))

  return {
    htmlContent,
    editor: () => editorRef.value.editor,
    element: () => host.querySelector('.tiptap.ProseMirror'),
    cleanup: () => {
      app.unmount()
      host.remove()
    }
  }
}

const paragraphTexts = (editor) =>
  editor.getJSON().content.map((node) => node.content?.map((child) => child.text).join('') || '')

describe('conversation editor paste', () => {
  it('mounts and preserves blank lines from a real paste', async () => {
    setActivePinia(createPinia())
    const host = document.createElement('div')
    document.body.append(host)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/', component: { template: '<div />' } }]
    })
    await router.push('/')
    await router.isReady()

    const app = createApp({
      render: () => h(TooltipProvider, () => h(ConversationEditor, {
        placeholder: '',
        showFormatting: false,
        showAi: false,
        autoFocus: false,
        enableTypingIndicator: false,
        enableFormatting: true,
        enableImages: false
      }))
    })
    app.use(router)
    app.mount(host)
    await nextTick()
    await new Promise(resolve => setTimeout(resolve, 0))

    await paste(host.querySelector('.tiptap.ProseMirror'), 'text/plain', 'plain\n\nmultiline')

    const html = host.querySelector('.tiptap.ProseMirror').innerHTML
    expect(html).toContain('<p>plain</p>')
    expect(html).toContain('<p><br class="ProseMirror-trailingBreak"></p>')
    expect(html).toContain('<p>multiline</p>')
    app.unmount()
    host.remove()
  })

  it('applies an external draft that loads during composition once composition ends', async () => {
    setActivePinia(createPinia())
    const host = document.createElement('div')
    document.body.append(host)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/', component: { template: '<div />' } }]
    })
    await router.push('/')
    await router.isReady()

    const htmlContent = ref('')
    const editorRef = ref(null)
    const EditorCapture = {
      setup() {
        return () => h(ConversationEditor, {
          placeholder: '',
          showFormatting: false,
          showAi: false,
          autoFocus: false,
          enableTypingIndicator: false,
          enableFormatting: true,
          enableImages: false,
          htmlContent: htmlContent.value,
          'onUpdate:htmlContent': (value) => { htmlContent.value = value },
          ref: editorRef
        })
      }
    }
    const app = createApp({
      render: () => h(TooltipProvider, () => h(EditorCapture))
    })
    app.use(router)
    app.mount(host)
    await nextTick()
    await new Promise(resolve => setTimeout(resolve, 0))

    const editorElement = () => host.querySelector('.tiptap.ProseMirror')
    const editor = () => editorRef.value.editor
    editorElement().dispatchEvent(new Event('compositionstart'))
    editor().commands.insertContent('typed')
    htmlContent.value = '<p>external draft</p>'
    await nextTick()
    editorElement().dispatchEvent(new Event('compositionend'))
    await settlePastCompositionFlush()
    await nextTick()

    const html = host.querySelector('.tiptap.ProseMirror').innerHTML
    expect(html).toContain('<p>external draft</p>')
    expect(html).not.toContain('<p>typed</p>')
    expect(htmlContent.value).toBe(html)
    app.unmount()
    host.remove()
  })

  it('keeps an updated external draft that arrives after composition ends', async () => {
    setActivePinia(createPinia())
    const host = document.createElement('div')
    document.body.append(host)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/', component: { template: '<div />' } }]
    })
    await router.push('/')
    await router.isReady()

    const htmlContent = ref('')
    const app = createApp({
      render: () => h(TooltipProvider, () => h(ConversationEditor, {
        placeholder: '',
        showFormatting: false,
        showAi: false,
        autoFocus: false,
        enableTypingIndicator: false,
        enableFormatting: true,
        enableImages: false,
        htmlContent: htmlContent.value,
        'onUpdate:htmlContent': (value) => { htmlContent.value = value }
      }))
    })
    app.use(router)
    app.mount(host)
    await nextTick()
    await new Promise(resolve => setTimeout(resolve, 0))

    const editor = () => host.querySelector('.tiptap.ProseMirror')
    editor().dispatchEvent(new Event('compositionstart'))
    htmlContent.value = '<p>old pending</p>'
    await nextTick()
    editor().dispatchEvent(new Event('compositionend'))
    htmlContent.value = '<p>new external content</p>'
    await settlePastCompositionFlush()
    await nextTick()

    const html = host.querySelector('.tiptap.ProseMirror').innerHTML
    expect(html).toContain('<p>new external content</p>')
    expect(html).not.toContain('old pending')
    app.unmount()
    host.remove()
  })

  it('normalizes an external clear to an empty string', async () => {
    const { htmlContent, editor, cleanup } = await mountEditor('<p>hello</p>')

    htmlContent.value = ''
    await nextTick()

    expect(htmlContent.value).toBe('')
    expect(editor().isEmpty).toBe(true)
    cleanup()
  })

  it('emits an empty string when the user deletes all content', async () => {
    const { htmlContent, editor, cleanup } = await mountEditor('<p>hello</p>')

    editor().commands.selectAll()
    editor().commands.deleteSelection()
    await nextTick()

    expect(htmlContent.value).toBe('')
    expect(editor().isEmpty).toBe(true)
    cleanup()
  })

  it('keeps an external clear that arrives during composition empty', async () => {
    const { htmlContent, editor, element, cleanup } = await mountEditor('<p>hello</p>')

    element().dispatchEvent(new Event('compositionstart'))
    htmlContent.value = ''
    await nextTick()
    element().dispatchEvent(new Event('compositionend'))
    await settlePastCompositionFlush()
    await nextTick()

    expect(htmlContent.value).toBe('')
    expect(editor().isEmpty).toBe(true)
    cleanup()
  })

  it.each([
    ['a\n', ['a']],
    ['a\n\n', ['a', '']],
    ['a\r\nb\r\n', ['a', 'b']]
  ])('trims one trailing newline from pasted %j', async (text, expected) => {
    const { editor, element, cleanup } = await mountEditor()

    await paste(element(), 'text/plain', text)

    expect(paragraphTexts(editor())).toEqual(expected)
    cleanup()
  })
})
