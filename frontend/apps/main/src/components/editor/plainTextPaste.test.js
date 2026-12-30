// @vitest-environment jsdom

import { describe, expect, it } from 'vitest'
import { Editor } from '@tiptap/vue-3'
import { buildConversationExtensions } from './editorExtensions'
import { parsePlainTextToSlice } from './plainTextPaste'

const clipboardTextParser = (text, $context) =>
  parsePlainTextToSlice(text, $context.doc.type.schema, $context.marks())

const createEditor = ({ content = '', enableFormatting = false, withClipboardParser = false } = {}) =>
  new Editor({
    extensions: buildConversationExtensions({
      getPlaceholder: () => '',
      enableFormatting,
      enableImages: false
    }),
    content,
    ...(withClipboardParser ? { editorProps: { clipboardTextParser } } : {})
  })

// jsdom does not provide ClipboardEvent, and the view only needs preventDefault on the event.
const pasteEvent = () => ({ preventDefault () {} })

describe('plain text paste', () => {
  it('preserves empty lines in plain text paste', () => {
    const editor = createEditor()
    const slice = parsePlainTextToSlice('a\n\nb', editor.schema, [])

    expect(slice.content.childCount).toBe(3)
    expect(slice.content.child(0).textContent).toBe('a')
    expect(slice.content.child(1).childCount).toBe(0)
    expect(slice.content.child(2).textContent).toBe('b')
    editor.destroy()
  })

  it('keeps each newline as a paragraph break without collapsing runs', () => {
    const editor = createEditor()
    const slice = parsePlainTextToSlice('a\r\n\r\n\r\nb', editor.schema, [])

    expect(slice.content.childCount).toBe(4)
    expect(slice.content.child(0).textContent).toBe('a')
    expect(slice.content.child(1).childCount).toBe(0)
    expect(slice.content.child(2).childCount).toBe(0)
    expect(slice.content.child(3).textContent).toBe('b')
    editor.destroy()
  })

  it('leaves single-line paste to the default inline parser', () => {
    const editor = createEditor()

    expect(parsePlainTextToSlice('single line', editor.schema, [])).toBeNull()
    expect(parsePlainTextToSlice('', editor.schema, [])).toBeNull()
    editor.destroy()
  })

  it('keeps marks from the paste context', () => {
    const editor = createEditor({ enableFormatting: true })
    const bold = editor.schema.marks.bold.create()

    const slice = parsePlainTextToSlice('bold\n\nline', editor.schema, [bold])

    expect(slice.content.child(0).firstChild.marks.map((mark) => mark.type.name)).toEqual(['bold'])
    expect(slice.content.child(2).firstChild.marks.map((mark) => mark.type.name)).toEqual(['bold'])
    editor.destroy()
  })

  it('uses the clipboard parser only for plain text', () => {
    const editor = createEditor({ enableFormatting: true, withClipboardParser: true })

    editor.view.pasteHTML('<p><strong>bold</strong></p><p>second</p>', pasteEvent())

    expect(editor.getHTML()).toBe('<p><strong>bold</strong></p><p>second</p>')
    editor.destroy()
  })

  it('pastes plain text into the middle of a paragraph', () => {
    const editor = createEditor({
      content: '<p>hello world</p>',
      withClipboardParser: true
    })
    editor.commands.setTextSelection(6)

    editor.view.pasteText('a\n\nb', pasteEvent())

    expect(editor.getJSON().content.map((node) => node.content?.map((child) => child.text).join('') || ''))
      .toEqual(['helloa', '', 'b world'])
    editor.destroy()
  })
})
