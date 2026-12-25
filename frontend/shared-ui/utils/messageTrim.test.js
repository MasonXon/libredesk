// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { trimHtmlEdges, trimTextEdges } from './messageTrim.js'

describe('trimTextEdges', () => {
  it('trims whitespace and non-breaking spaces at both edges', () => {
    expect(trimTextEdges('\n\n  hello  \n\n')).toBe('hello')
    expect(trimTextEdges('\u00a0\u00a0hello\u00a0')).toBe('hello')
  })

  it('keeps line breaks inside the text', () => {
    expect(trimTextEdges('\n\nfirst\n\nsecond\n')).toBe('first\n\nsecond')
  })
})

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

  it('keeps the space before an inline image', () => {
    const html = '<p>hello <img src="https://e/x.png"></p>'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('keeps the space after an inline image', () => {
    const html = '<p><img src="https://e/x.png"> hello</p>'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('keeps indentation and trailing newlines inside pre and code', () => {
    const html = '<pre><code>  indented\n    more\n</code></pre>'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('keeps newlines inside pre and code', () => {
    // HTML parsing drops a single newline right after <pre>; the rest must survive trimming.
    expect(trimHtmlEdges('<pre>\n<code>foo</code>\n</pre>')).toBe('<pre><code>foo</code>\n</pre>')
  })

  it('keeps newlines around highlighted spans in code blocks', () => {
    const html = '<pre><code>\n<span>x</span>\n</code></pre>'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('keeps spaces around nested code in pre', () => {
    const html = '<pre>  <code>foo</code>  </pre>'
    expect(trimHtmlEdges(html)).toBe(html)
  })

  it('keeps br line breaks inside pre', () => {
    for (const html of ['<pre>line1<br></pre>', '<pre><br>x</pre>']) {
      expect(trimHtmlEdges(html)).toBe(html)
    }
  })

  it('returns empty string when only whitespace and line breaks remain', () => {
    expect(trimHtmlEdges('<br><p>   </p><br>')).toBe('')
  })
})
