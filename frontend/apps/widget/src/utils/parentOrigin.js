export function getParentOrigin() {
  const value = new URLSearchParams(window.location.search).get('parent_origin')
  if (!value) return ''
  try {
    const url = new URL(value)
    if ((url.protocol !== 'http:' && url.protocol !== 'https:') || url.origin !== value) return ''
    return url.origin
  } catch {
    return ''
  }
}
