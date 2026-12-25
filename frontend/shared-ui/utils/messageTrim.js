export const BLANK_TEXT = /^[\s\u00a0]*$/
const EMBEDDED_SELECTOR = 'img, video, audio, iframe, table, hr'
const PRESERVE_WHITESPACE_SELECTOR = 'pre, code, textarea'

const isPreformatted = (node) =>
  Boolean(
    (node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement)?.closest(
      PRESERVE_WHITESPACE_SELECTOR
    )
  )

const isBlankNode = (node) => {
  if (isPreformatted(node)) return false
  if (node.nodeType === Node.TEXT_NODE) return BLANK_TEXT.test(node.textContent)
  if (node.nodeType !== Node.ELEMENT_NODE) return false
  if (node.tagName === 'BR') return true
  // The node itself can be the embedded content (e.g. a body that is just an image).
  const embedded = node.matches(EMBEDDED_SELECTOR) || node.querySelector(EMBEDDED_SELECTOR)
  const preformatted = node.querySelector(PRESERVE_WHITESPACE_SELECTOR)
  return !embedded && !preformatted && BLANK_TEXT.test(node.textContent)
}

// Mail clients wrap bodies in empty line breaks; dropping them keeps bubbles tight to their text.
const trimBlankEdges = (parent) => {
  if (parent.matches(PRESERVE_WHITESPACE_SELECTOR)) return
  while (parent.firstChild && isBlankNode(parent.firstChild)) parent.firstChild.remove()
  while (parent.lastChild && isBlankNode(parent.lastChild)) parent.lastChild.remove()
  if (parent.firstElementChild) trimBlankEdges(parent.firstElementChild)
  if (parent.lastElementChild && parent.lastElementChild !== parent.firstElementChild) {
    trimBlankEdges(parent.lastElementChild)
  }
}

const hasContentBefore = (node, root) => {
  for (let current = node; current && current !== root; current = current.parentNode) {
    for (let sibling = current.previousSibling; sibling; sibling = sibling.previousSibling) {
      if (!isBlankNode(sibling)) return true
    }
  }
  return false
}

const hasContentAfter = (node, root) => {
  for (let current = node; current && current !== root; current = current.parentNode) {
    for (let sibling = current.nextSibling; sibling; sibling = sibling.nextSibling) {
      if (!isBlankNode(sibling)) return true
    }
  }
  return false
}

const trimEdgeTextNodes = (body) => {
  const walker = body.ownerDocument.createTreeWalker(body, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  const first = nodes[0]
  const last = nodes[nodes.length - 1]
  if (!first) return
  if (!isPreformatted(first) && !hasContentBefore(first, body)) {
    first.textContent = first.textContent.replace(/^[\s\u00a0]+/, '')
  }
  if (!isPreformatted(last) && !hasContentAfter(last, body)) {
    last.textContent = last.textContent.replace(/[\s\u00a0]+$/, '')
  }
}

export const trimTextEdges = (text) => String(text ?? '').replace(/^[\s\u00a0]+|[\s\u00a0]+$/g, '')

export const trimHtmlEdges = (html) => {
  const doc = new DOMParser().parseFromString(String(html ?? ''), 'text/html')
  trimBlankEdges(doc.body)
  trimEdgeTextNodes(doc.body)
  return doc.body.innerHTML
}
