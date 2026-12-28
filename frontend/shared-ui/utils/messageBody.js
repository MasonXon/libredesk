import { QUOTE_CONTAINERS, QUOTE_SPLITTERS } from './quotedContent.js'

const IMAGE_EXTENSIONS = ['.png', '.jpg', '.jpeg', '.gif', '.webp', '.avif', '.bmp']
const APP_UPLOAD_PATH = /^\/uploads\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const OSS_COMMENT_IMAGE_HOST = 'opencsg-public-resource.oss-cn-beijing.aliyuncs.com'
const OSS_COMMENT_IMAGE_PATH = /^\/comment\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const TRAILING_PUNCTUATION_CHAR = /[.,;:!?)\]}，。；：！？）】]/
const TOKEN_PATTERN = /!\[([^\]]*)\]\(\s*([^)\s]+)\s*\)|\[([^\]]*)\]\(\s*([^)\s]+)\s*\)|https?:\/\/[^\s<>"'`]+/gi
const ENHANCE_SKIP_SELECTOR = 'a, code, pre, kbd, samp, script, style, textarea'
const UNSUBSCRIBE_PATTERN = /unsubscribe|退订|取消订阅/i
const DEFAULT_ALLOWED_LINK_SCHEMAS = ['cid', 'https', 'http', 'mailto']

const currentOrigin = () => window.location.origin
const currentHostname = () => window.location.hostname

const isAppUploadPath = (pathname) => APP_UPLOAD_PATH.test(pathname)

export const isImageUrl = (rawURL) => {
  if (typeof rawURL !== 'string') return false
  const value = rawURL.trim()
  if (APP_UPLOAD_PATH.test(value.split(/[?#]/, 1)[0])) return true

  let parsed
  try {
    parsed = new URL(value)
  } catch {
    return false
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return false
  if (parsed.origin === currentOrigin() && isAppUploadPath(parsed.pathname)) return true
  // Comment attachments on the OSS bucket carry no extension and are served as
  // application/octet-stream, so only the host plus UUID path identifies them.
  if (parsed.hostname === OSS_COMMENT_IMAGE_HOST && OSS_COMMENT_IMAGE_PATH.test(parsed.pathname)) return true
  return IMAGE_EXTENSIONS.some((extension) => parsed.pathname.toLowerCase().endsWith(extension))
}

const isHTTPURL = (rawURL) => {
  try {
    const parsed = new URL(rawURL)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

const isRenderableImageURL = (rawURL) => isImageUrl(rawURL)

const pushTextToken = (tokens, text) => {
  if (!text) return
  const previous = tokens[tokens.length - 1]
  if (previous?.type === 'text') {
    previous.text += text
    return
  }
  tokens.push({ type: 'text', text })
}

const stripTrailingPunctuation = (rawURL) => {
  let url = rawURL
  while (url.length > 0 && TRAILING_PUNCTUATION_CHAR.test(url[url.length - 1])) {
    const last = url[url.length - 1]
    if (last === ')' && balanced(url, '(', ')') >= 0) break
    if (last === ']' && balanced(url, '[', ']') >= 0) break
    url = url.slice(0, -1)
  }
  return { url, trailing: rawURL.slice(url.length) }
}

const balanced = (value, opening, closing) => {
  let depth = 0
  for (const char of value) {
    if (char === opening) depth += 1
    else if (char === closing) depth -= 1
  }
  return depth
}

export const parseTextBody = (content) => {
  const text = typeof content === 'string' ? content : ''
  const tokens = []
  let cursor = 0
  TOKEN_PATTERN.lastIndex = 0

  for (let match = TOKEN_PATTERN.exec(text); match; match = TOKEN_PATTERN.exec(text)) {
    pushTextToken(tokens, text.slice(cursor, match.index))

    if (match[2] !== undefined) {
      const rawURL = match[2]
      if (isRenderableImageURL(rawURL)) {
        tokens.push({ type: 'image', src: rawURL, alt: match[1] || '' })
      } else {
        pushTextToken(tokens, match[0])
      }
    } else if (match[4] !== undefined) {
      const rawURL = match[4]
      if (isRenderableImageURL(rawURL)) {
        tokens.push({ type: 'image', src: rawURL, alt: match[3] || '' })
      } else if (isHTTPURL(rawURL)) {
        tokens.push({ type: 'link', href: rawURL, label: match[3] || rawURL })
      } else {
        pushTextToken(tokens, match[0])
      }
    } else {
      const { url, trailing } = stripTrailingPunctuation(match[0])
      if (isRenderableImageURL(url)) {
        tokens.push({ type: 'image', src: url, alt: '' })
        pushTextToken(tokens, trailing)
      } else if (isHTTPURL(url)) {
        tokens.push({ type: 'link', href: url, label: url })
        pushTextToken(tokens, trailing)
      } else {
        pushTextToken(tokens, match[0])
      }
    }
    cursor = match.index + match[0].length
  }
  pushTextToken(tokens, text.slice(cursor))
  return tokens
}

const createEnhancedNode = (doc, token) => {
  if (token.type === 'link') {
    const link = doc.createElement('a')
    link.href = token.href
    link.target = '_blank'
    link.rel = 'noopener noreferrer'
    link.className = 'underline break-all'
    link.textContent = token.label
    return link
  }
  const image = doc.createElement('img')
  image.src = token.src
  image.alt = token.alt
  image.loading = 'lazy'
  image.decoding = 'async'
  image.referrerPolicy = 'no-referrer'
  return image
}

export const enhanceHtmlBody = (html) => {
  if (!html) return ''
  const doc = new DOMParser().parseFromString(String(html), 'text/html')
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT)
  const textNodes = []
  while (walker.nextNode()) {
    if (!walker.currentNode.parentElement?.closest(ENHANCE_SKIP_SELECTOR)) {
      textNodes.push(walker.currentNode)
    }
  }

  for (const node of textNodes) {
    const tokens = parseTextBody(node.textContent)
    if (tokens.every((token) => token.type === 'text')) continue

    const fragment = doc.createDocumentFragment()
    for (const token of tokens) {
      fragment.append(
        token.type === 'text'
          ? doc.createTextNode(token.text)
          : createEnhancedNode(doc, token)
      )
    }
    node.replaceWith(fragment)
  }
  return doc.body.innerHTML
}

const proxiedImageSrc = (src, imageProxyPath) => {
  const origin = currentOrigin()
  if (src.startsWith('/') && !src.startsWith('//')) return `${origin}${src}`
  if (!isHTTPURL(src)) return ''

  const parsed = new URL(src)
  if (!imageProxyPath || parsed.origin === origin) return src
  return `${origin}${imageProxyPath}?url=${encodeURIComponent(src)}`
}

export const proxyHtmlImages = (html, imageProxyPath) => {
  if (!html) return ''
  const doc = new DOMParser().parseFromString(String(html), 'text/html')
  for (const image of doc.body.querySelectorAll('img')) {
    const src = image.getAttribute('src')?.trim() || ''
    if (!src) continue
    if (src.toLowerCase().startsWith('cid:')) continue

    const proxied = proxiedImageSrc(src, imageProxyPath)
    if (proxied) {
      image.setAttribute('src', proxied)
    } else {
      image.removeAttribute('src')
    }
  }
  for (const image of doc.body.querySelectorAll('img')) {
    image.setAttribute('loading', 'lazy')
    image.setAttribute('decoding', 'async')
    image.setAttribute('referrerpolicy', 'no-referrer')
  }
  return doc.body.innerHTML
}

export const imageProxyURL = (src, imageProxyPath) => {
  if (!src) return ''
  return proxiedImageSrc(src, imageProxyPath) || src
}

export const rewriteMessageLink = (href, allowedSchemas = DEFAULT_ALLOWED_LINK_SCHEMAS) => {
  if (typeof href !== 'string') return ''
  if (href.startsWith('/') && !href.startsWith('//')) return `${window.location.origin}${href}`
  return allowedSchemas.includes(href.toLowerCase().split(':')[0]) ? href : ''
}

const originalImageURL = (src, imageProxyPath) => {
  try {
    const parsed = new URL(src, window.location.origin)
    if (imageProxyPath && parsed.pathname === imageProxyPath) {
      return parsed.searchParams.get('url') || src
    }
  } catch {
    return src
  }
  return src
}

const replaceBrokenImage = (image, imageProxyPath, onReplaced) => {
  const source = image.getAttribute('src') || ''
  if (!source) {
    image.remove()
    onReplaced()
    return
  }
  const originalURL = originalImageURL(source, imageProxyPath)
  if (!/^https?:\/\//i.test(originalURL)) {
    image.replaceWith(document.createTextNode(image.getAttribute('alt') || ''))
    onReplaced()
    return
  }
  const link = document.createElement('a')
  link.href = originalURL
  link.target = '_blank'
  link.rel = 'noopener noreferrer'
  link.className = 'underline break-all'
  link.textContent = image.getAttribute('alt') || originalURL
  image.replaceWith(link)
  onReplaced()
}

export const prepareRenderedImages = (
  rootEl,
  imageProxyPath,
  preparedImages,
  onReplaced = () => {}
) => {
  const images = rootEl?.querySelectorAll?.('img') ?? []
  images.forEach((image) => {
    image.setAttribute('loading', 'lazy')
    image.setAttribute('decoding', 'async')
    image.setAttribute('referrerpolicy', 'no-referrer')
    if (preparedImages.has(image)) return
    preparedImages.add(image)
    image.addEventListener(
      'error',
      () => replaceBrokenImage(image, imageProxyPath, onReplaced),
      { once: true }
    )
    if (image.complete && image.naturalWidth === 0) {
      replaceBrokenImage(image, imageProxyPath, onReplaced)
    }
  })
}

const removeQuotedContent = (doc) => {
  doc.querySelectorAll(QUOTE_CONTAINERS.join(',')).forEach((element) => element.remove())
  for (const selector of QUOTE_SPLITTERS) {
    doc.querySelectorAll(selector).forEach((marker) => {
      for (let node = marker; node;) {
        const next = node.nextSibling
        node.remove()
        node = next
      }
    })
  }
}

const appendPreviewURL = (urls, rawURL, label, { max }) => {
  if (urls.length >= max || !isHTTPURL(rawURL) || isImageUrl(rawURL)) return
  const parsed = new URL(rawURL)
  if (parsed.hostname === currentHostname()) return
  if (UNSUBSCRIBE_PATTERN.test(rawURL) || UNSUBSCRIBE_PATTERN.test(label || '')) return
  if (!urls.includes(rawURL)) urls.push(rawURL)
}

const collectFromNode = (node, urls, options) => {
  if (urls.length >= options.max) return
  if (node.nodeType === Node.TEXT_NODE) {
    for (const token of parseTextBody(node.textContent)) {
      if (token.type === 'link') appendPreviewURL(urls, token.href, token.label, options)
    }
    return
  }
  if (node.nodeType !== Node.ELEMENT_NODE) return

  const tag = node.tagName.toLowerCase()
  if (tag === 'a') {
    const wrapsOnlyImage = Boolean(node.querySelector('img')) && !node.textContent.trim()
    if (!wrapsOnlyImage) {
      appendPreviewURL(urls, node.getAttribute('href') || '', node.textContent, options)
    }
    return
  }
  if (['code', 'pre', 'kbd', 'samp', 'script', 'style', 'textarea'].includes(tag)) return
  for (const child of node.childNodes) {
    collectFromNode(child, urls, options)
    if (urls.length >= options.max) return
  }
}

export const collectPreviewUrls = (htmlOrText, { max = 3 } = {}) => {
  if (!htmlOrText) return []
  const doc = new DOMParser().parseFromString(String(htmlOrText), 'text/html')
  removeQuotedContent(doc)
  const urls = []
  const options = { max: Math.max(0, max) }
  for (const child of doc.body.childNodes) {
    collectFromNode(child, urls, options)
    if (urls.length >= options.max) break
  }
  return urls
}
