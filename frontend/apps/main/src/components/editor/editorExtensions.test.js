// @vitest-environment jsdom

import { describe, expect, it } from 'vitest'
import { Editor } from '@tiptap/vue-3'
import { buildConversationExtensions } from './editorExtensions'

const tableHTML = `
  <table style="background-color: #fff; width: 80%;">
    <tbody>
      <tr>
        <td style="color: #333; padding: 2px;">cell</td>
        <th style="color: #333; padding: 2px;">header</th>
      </tr>
    </tbody>
  </table>
`

describe('table default styles', () => {
  it('stays idempotent after repeated HTML round trips', () => {
    const editor = new Editor({
      extensions: buildConversationExtensions({ getPlaceholder: () => '' }),
      content: tableHTML
    })

    let html = editor.getHTML()
    for (let pass = 0; pass < 3; pass += 1) {
      editor.commands.setContent(html, false)
      html = editor.getHTML()
    }

    const content = document.createElement('div')
    content.innerHTML = editor.getHTML()
    const styles = [...content.querySelectorAll('[style]')].map(
      (element) => element.getAttribute('style')
    )
    const tableStyle = styles.find(style => style.includes('table-layout: fixed'))
    const cellStyle = styles.find(style => style.includes('box-sizing: border-box'))
    const headerStyle = styles.find(style => style.includes('background-color: rgb(248, 249, 250)'))
    expect(tableStyle).toContain('background-color: rgb(255, 255, 255)')
    expect(cellStyle).toBeDefined()
    expect(headerStyle).toBeDefined()
    expect(tableStyle.match(/background-color: rgb\(255, 255, 255\)/g)).toHaveLength(1)
    expect(cellStyle.match(/color: rgb\(51, 51, 51\)/g)).toHaveLength(1)
    expect(cellStyle).toContain('border: 1px solid rgb(222, 226, 230) !important')
    expect(headerStyle).toContain('font-weight: bold !important')
    expect(editor.getHTML()).toBe(html)
    editor.destroy()
  })

  it('does not split semicolons inside quoted url values', () => {
    const editor = new Editor({
      extensions: buildConversationExtensions({ getPlaceholder: () => '' }),
      content: `<table><tbody><tr><td style="background-image: url('data:image/png;base64,abc;def')">cell</td></tr></tbody></table>`
    })

    expect(editor.getHTML()).toContain(`background-image: url(&quot;data:image/png;base64,abc;def&quot;)`)
    expect(editor.getHTML()).not.toContain(`abc; def`)
    editor.destroy()
  })

  it('does not split semicolons inside unquoted url values', () => {
    const editor = new Editor({
      extensions: buildConversationExtensions({ getPlaceholder: () => '' }),
      content: `<table><tbody><tr><td style="background-image: url(data:image/png;base64,abc;def)">cell</td></tr></tbody></table>`
    })

    expect(editor.getHTML()).toContain('background-image')
    expect(editor.getHTML()).toContain('data:image/png;base64,abc;def')
    expect(editor.getHTML()).not.toContain('base64,abc; def')
    editor.destroy()
  })

  it('keeps declarations with nested parentheses', () => {
    const editor = new Editor({
      extensions: buildConversationExtensions({ getPlaceholder: () => '' }),
      content: `<table><tbody><tr><td style="padding: calc(2px + var(--x)) !important;">cell</td></tr></tbody></table>`
    })

    expect(editor.getHTML()).toContain('padding')
    expect(editor.getHTML()).toContain('calc(2px + var(--x))')
    editor.destroy()
  })
})
