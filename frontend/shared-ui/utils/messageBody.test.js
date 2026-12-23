// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from 'vitest'
import {
  collectPreviewUrls,
  enhanceHtmlBody,
  imageProxyURL,
  isImageUrl,
  parseTextBody,
  prepareRenderedImages,
  rewriteMessageLink,
  proxyHtmlImages
} from './messageBody.js'

const UPLOAD_URL = '/uploads/12345678-1234-1234-1234-123456789abc'
const BARE_IMAGE_URL =
  'https://opencsg-public-resource.oss-cn-beijing.aliyuncs.com/comment/shot.jpg?x-oss-process=image/resize,w_800'

describe('message body parsing', () => {
  beforeEach(() => {
    window.history.replaceState({}, '', '/inbox')
  })

  it('parses markdown images, links and bare URLs in order', () => {
    expect(
      parseTextBody(`see ![shot](https://example.com/a.png) and [docs](https://example.com/docs) or https://example.com/x.`)
    ).toEqual([
      { type: 'text', text: 'see ' },
      { type: 'image', src: 'https://example.com/a.png', alt: 'shot' },
      { type: 'text', text: ' and ' },
      { type: 'link', href: 'https://example.com/docs', label: 'docs' },
      { type: 'text', text: ' or ' },
      { type: 'link', href: 'https://example.com/x', label: 'https://example.com/x' },
      { type: 'text', text: '.' }
    ])
  })

  it('turns image markdown links into images and keeps unsafe schemes as text', () => {
    expect(parseTextBody(`[photo](https://example.com/a.webp) ![x](javascript:alert(1))`)).toEqual([
      { type: 'image', src: 'https://example.com/a.webp', alt: 'photo' },
      { type: 'text', text: ' ![x](javascript:alert(1))' }
    ])
  })

  it('strips configured trailing punctuation from bare URLs', () => {
    expect(parseTextBody('(https://example.com/path）； next')).toEqual([
      { type: 'text', text: '(' },
      { type: 'link', href: 'https://example.com/path', label: 'https://example.com/path' },
      { type: 'text', text: '）； next' }
    ])
  })

  it('keeps balanced parentheses inside bare URLs', () => {
    expect(parseTextBody('https://en.wikipedia.org/wiki/Foo_(bar)')).toEqual([
      {
        type: 'link',
        href: 'https://en.wikipedia.org/wiki/Foo_(bar)',
        label: 'https://en.wikipedia.org/wiki/Foo_(bar)'
      }
    ])
  })

  it('parses bare image URLs with query strings and trailing punctuation as images', () => {
    expect(parseTextBody(`(${BARE_IMAGE_URL}); next`)).toEqual([
      { type: 'text', text: '(' },
      { type: 'image', src: BARE_IMAGE_URL, alt: '' },
      { type: 'text', text: '); next' }
    ])
  })

  it('recognizes raster and app-upload images only', () => {
    expect(isImageUrl('https://example.com/a.JPG?size=2')).toBe(true)
    expect(isImageUrl('https://example.com/a.svg')).toBe(false)
    expect(isImageUrl(UPLOAD_URL)).toBe(true)
    expect(isImageUrl('/uploads/a.png')).toBe(false)
  })
})

describe('HTML enhancement', () => {
  it('enhances text nodes but skips code and existing links', () => {
    const html = enhanceHtmlBody(
      '<p>see https://example.com/a</p><code>https://example.com/code</code><a href="https://example.com/existing">https://example.com/existing</a>'
    )
    const doc = new DOMParser().parseFromString(html, 'text/html')
    expect(doc.querySelectorAll('a')).toHaveLength(2)
    expect(doc.querySelector('code').textContent).toBe('https://example.com/code')
    expect(doc.querySelectorAll('a')[0].textContent).toBe('https://example.com/a')
  })

  it('turns a bare image URL in text into an img node', () => {
    const html = enhanceHtmlBody(`<p>${BARE_IMAGE_URL}.</p>`)
    const doc = new DOMParser().parseFromString(html, 'text/html')
    expect(doc.querySelector('img')?.getAttribute('src')).toBe(BARE_IMAGE_URL)
    expect(doc.querySelector('a')).toBeNull()
  })

  it('proxies external images and resolves app-relative upload images', () => {
    const html = proxyHtmlImages(
      `<img src="https://cdn.example.com/a.png"><img src="${UPLOAD_URL}"><img src="cid:inline"><img src="//cdn.example.com/x.png"><img src="javascript:alert(1)">`,
      '/api/v1/link-previews/image'
    )
    const images = new DOMParser().parseFromString(html, 'text/html').querySelectorAll('img')
    expect(images[0].getAttribute('src')).toBe(
      `http://localhost:3000/api/v1/link-previews/image?url=${encodeURIComponent('https://cdn.example.com/a.png')}`
    )
    expect(images[1].getAttribute('src')).toBe(`http://localhost:3000${UPLOAD_URL}`)
    expect(images[2].getAttribute('src')).toBe('cid:inline')
    expect(images[3].hasAttribute('src')).toBe(false)
    expect(images[4].hasAttribute('src')).toBe(false)
    expect(imageProxyURL(UPLOAD_URL, '/api/v1/link-previews/image')).toBe(
      `http://localhost:3000${UPLOAD_URL}`
    )
  })

  it('rewrites message links with the allowed schemes', () => {
    expect(rewriteMessageLink('/uploads/a')).toBe('http://localhost:3000/uploads/a')
    expect(rewriteMessageLink('https://example.com/a')).toBe('https://example.com/a')
    expect(rewriteMessageLink('javascript:alert(1)')).toBe('')
  })

  it('replaces a failed proxied image with its original link', () => {
    const root = document.createElement('div')
    root.innerHTML = `<img src="http://localhost:3000/api/v1/link-previews/image?url=${encodeURIComponent('https://cdn.example.com/a.png')}" alt="A">`
    prepareRenderedImages(
      root,
      '/api/v1/link-previews/image',
      new WeakSet()
    )
    root.querySelector('img').dispatchEvent(new Event('error'))
    expect(root.querySelector('a').href).toBe('https://cdn.example.com/a.png')
    expect(root.querySelector('a').textContent).toBe('A')
  })
})

describe('link preview URL collection', () => {
  it('does not collect bare image URLs as previews', () => {
    expect(collectPreviewUrls(BARE_IMAGE_URL)).toEqual([])
    expect(collectPreviewUrls(`${BARE_IMAGE_URL} https://example.com/page`)).toEqual([
      'https://example.com/page'
    ])
  })

  it('deduplicates links, skips images, quotes and unsubscribe links, and caps results', () => {
    const html = enhanceHtmlBody(`
      <p>https://example.com/one https://example.com/two https://cdn.example.com/a.png</p>
      <a href="https://example.com/two">two</a>
      <a href="https://example.com/unsubscribe">Unsubscribe</a>
      <a href="https://example.com/image-link"><img src="https://cdn.example.com/b.png"></a>
      <blockquote><a href="https://example.com/quoted">quoted</a></blockquote>
      <a href="https://example.com/three">three</a>
      <a href="https://example.com/four">four</a>
    `)
    expect(collectPreviewUrls(html)).toEqual([
      'https://example.com/one',
      'https://example.com/two',
      'https://example.com/three'
    ])
  })
})
