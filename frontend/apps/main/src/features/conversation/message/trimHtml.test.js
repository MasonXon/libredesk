// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { trimHtmlEdges } from './trimHtml.js'

describe('trimHtmlEdges', () => {
  it('keeps a body that only holds an image', () => {
    const html = '<img src="https://example.com/uploads/paste.png" alt="paste.png">'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('keeps an image wrapped in a single element', () => {
    const html = '<div><img src="https://example.com/uploads/paste.png"></div>'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('drops blank edge nodes and trims edge whitespace', () => {
    expect(trimHtmlEdges('<br><p>  hello  </p><br>')).toBe('<p>hello</p>')
  })
})
