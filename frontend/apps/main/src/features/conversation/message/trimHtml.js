export const BLANK_TEXT = /^[\s\u00a0]*$/
const EMBEDDED_SELECTOR = 'img, video, audio, iframe, table, hr'

export const isBlankNode = (node) => {
  if (node.nodeType === Node.TEXT_NODE) return BLANK_TEXT.test(node.textContent)
  if (node.nodeType !== Node.ELEMENT_NODE) return false
  if (node.tagName === 'BR') return true
  // The node itself can be the embedded content (e.g. a body that is just an image).
  const embedded = node.matches(EMBEDDED_SELECTOR) || node.querySelector(EMBEDDED_SELECTOR)
  return !embedded && BLANK_TEXT.test(node.textContent)
}

// Mail clients wrap bodies in empty line breaks; dropping them keeps bubbles tight to their text.
export const trimBlankEdges = (parent) => {
  while (parent.firstChild && isBlankNode(parent.firstChild)) parent.firstChild.remove()
  while (parent.lastChild && isBlankNode(parent.lastChild)) parent.lastChild.remove()
  if (parent.firstElementChild) trimBlankEdges(parent.firstElementChild)
  if (parent.lastElementChild && parent.lastElementChild !== parent.firstElementChild) {
    trimBlankEdges(parent.lastElementChild)
  }
}

const trimTextEdges = (body) => {
  const walker = body.ownerDocument.createTreeWalker(body, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  const first = nodes[0]
  const last = nodes[nodes.length - 1]
  if (first) first.textContent = first.textContent.replace(/^[\s\u00a0]+/, '')
  if (last) last.textContent = last.textContent.replace(/[\s\u00a0]+$/, '')
}

export const trimHtmlEdges = (html) => {
  const doc = new DOMParser().parseFromString(String(html), 'text/html')
  trimBlankEdges(doc.body)
  trimTextEdges(doc.body)
  return doc.body.innerHTML
}
