// @vitest-environment jsdom

import { describe, expect, it } from 'vitest'
import { Editor } from '@tiptap/vue-3'
import { buildConversationExtensions } from './editorExtensions'

const createPlainTextEditor = (content = '') =>
  new Editor({
    extensions: buildConversationExtensions({
      getPlaceholder: () => '',
      enableFormatting: false,
      enableImages: false
    }),
    content
  })

const collectNodeTypes = (node) => [
  node.type,
  ...(node.content?.flatMap(collectNodeTypes) ?? [])
]

describe('plain text conversation editor profile', () => {
  it('has no marks and strips formatted blocks', () => {
    const editor = createPlainTextEditor(
      '<p><strong>bold</strong></p><h1>title</h1><ul><li>item</li></ul>'
    )
    const nodeTypes = collectNodeTypes(editor.getJSON())

    expect(Object.keys(editor.schema.marks)).toEqual([])
    expect(nodeTypes).not.toContain('heading')
    expect(nodeTypes).not.toContain('bulletList')
    expect(nodeTypes).not.toContain('listItem')
    expect(editor.getHTML()).not.toContain('<strong>')
    expect(editor.getHTML()).not.toContain('<h1>')
    expect(editor.getHTML()).not.toContain('<ul>')
    editor.destroy()
  })

  it('drops images while keeping the surrounding text', () => {
    const editor = createPlainTextEditor()
    editor.commands.setContent('<p>hello <img src="https://example.test/a.png"></p>')

    expect(collectNodeTypes(editor.getJSON())).not.toContain('image')
    expect(editor.getText().trim()).toBe('hello')
    editor.destroy()
  })

  it('joins blocks with the configured separator', () => {
    const editor = createPlainTextEditor('<p>a</p><p>b</p>')

    expect(editor.getText({ blockSeparator: '\n' })).toBe('a\nb')
    editor.destroy()
  })

  it('keeps bold formatting in the default conversation profile', () => {
    const editor = new Editor({
      extensions: buildConversationExtensions({ getPlaceholder: () => '' }),
      content: '<p><strong>bold</strong></p>'
    })

    expect(editor.schema.marks.bold).toBeDefined()
    expect(editor.getJSON().content[0].content[0]).toEqual({
      type: 'text',
      text: 'bold',
      marks: [{ type: 'bold' }]
    })
    editor.destroy()
  })
})
