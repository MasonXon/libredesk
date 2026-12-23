// Runs against the RAW HTML stored on the message - before vue-letter
// renders. vue-letter prefixes every id/class with a random "msg_XYZ_" at
// render time, so any CSS that needs to match the rendered DOM must use
// attribute-suffix selectors (see .hide-quoted-text in main.scss).
//
// Scope: <blockquote> covers Gmail/Apple/Thunderbird *replies*. Gmail
// *forwards* wrap content in <div class="gmail_quote gmail_quote_container">
// instead. The id/class markers below cover the Microsoft variants
// (Outlook desktop/web/mac, Hotmail) and Yahoo Mail.
export const QUOTE_MARKERS = [
  '<blockquote',
  'id="divRplyFwdMsg"',
  'id="appendonsend"',
  'id="OLK_SRC_BODY_SECTION"',
  'class="OutlookMessageHeader"',
  'class="yahoo_quoted"',
  'gmail_quote_container'
]

export const containsQuoteMarkers = (html) => {
  if (!html) return false
  return QUOTE_MARKERS.some((marker) => html.includes(marker))
}

// The raw-HTML counterparts of the .hide-quoted-text rules. Elements in
// QUOTE_CONTAINERS hide themselves; elements in QUOTE_SPLITTERS also hide
// every following sibling.
export const QUOTE_CONTAINERS = [
  'blockquote',
  '[class*="yahoo_quoted"]',
  '[class*="gmail_quote_container"]',
  '[class*="protonmail_quote"]'
]

export const QUOTE_SPLITTERS = [
  '[id$="divRplyFwdMsg"]',
  '[id$="appendonsend"]',
  '[id$="OLK_SRC_BODY_SECTION"]',
  '[class*="OutlookMessageHeader"]'
]

// A reply whose entire body is quoted history renders as an empty bubble
// once the quote is hidden. Callers use this to start such messages
// expanded, so the quoted image or text is still visible.
export const isQuoteOnly = (html) => {
  if (!html || !containsQuoteMarkers(html)) return false

  const doc = new DOMParser().parseFromString(html, 'text/html')
  doc.querySelectorAll(QUOTE_CONTAINERS.join(',')).forEach((el) => el.remove())
  for (const selector of QUOTE_SPLITTERS) {
    doc.querySelectorAll(selector).forEach((marker) => {
      for (let node = marker; node;) {
        const next = node.nextSibling
        node.remove()
        node = next
      }
    })
  }

  const text = (doc.body.textContent || '').trim()
  return text === '' && !doc.body.querySelector('img, picture, video, audio')
}
