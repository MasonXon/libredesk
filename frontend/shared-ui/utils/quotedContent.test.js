// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { isQuoteOnly } from './quotedContent.js'

describe('isQuoteOnly', () => {
  it('returns false for a plain message', () => {
    expect(isQuoteOnly('<p>Hello</p>')).toBe(false)
  })

  it('returns false for an empty message', () => {
    expect(isQuoteOnly('')).toBe(false)
  })

  it('returns true when the body is a blockquote holding the only image', () => {
    const html = '<div><br><blockquote type="cite"><div>wrote:</div>' +
      '<div><img alt="screenshot.png" src="https://desk.example.com/uploads/uuid?sig=a&amp;exp=1"></div>' +
      '</blockquote></div><br>'
    expect(isQuoteOnly(html)).toBe(true)
  })

  it('returns false when the reply has text above the quote', () => {
    expect(isQuoteOnly('<div>See below.</div><blockquote>quoted</blockquote>')).toBe(false)
  })

  it('returns false when the reply has an image above the quote', () => {
    const html = '<div><img src="https://desk.example.com/uploads/uuid"></div><blockquote>quoted</blockquote>'
    expect(isQuoteOnly(html)).toBe(false)
  })

  it('returns false when content follows an inline reply quote', () => {
    expect(isQuoteOnly('<blockquote>quoted</blockquote><div>My answer</div>')).toBe(false)
  })

  it('returns true for a Gmail forward container without other content', () => {
    const html = '<div dir="ltr"><br></div><div class="gmail_quote gmail_quote_container">' +
      '<div>Forwarded message</div></div>'
    expect(isQuoteOnly(html)).toBe(true)
  })

  it('returns false when an Outlook body marker has content before it', () => {
    const html = '<div>Reply text</div><div id="divRplyFwdMsg"><b>From:</b> someone</div>' +
      '<div>quoted body</div>'
    expect(isQuoteOnly(html)).toBe(false)
  })

  it('returns true when an Outlook body marker starts the message', () => {
    const html = '<div id="divRplyFwdMsg"><b>From:</b> someone</div><div>quoted body</div>'
    expect(isQuoteOnly(html)).toBe(true)
  })

  it('treats non-breaking spaces as empty', () => {
    expect(isQuoteOnly('<div>&nbsp;</div><blockquote>quoted</blockquote>')).toBe(true)
  })
})
