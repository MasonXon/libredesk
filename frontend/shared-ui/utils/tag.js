// Tags are free text, so their colour comes from the name itself: the same tag
// keeps the same tone everywhere without any per-tag configuration.
const TAG_TONE_CLASSES = [
  'border-primary-border bg-primary-soft text-primary-hover',
  'border-link/25 bg-link/10 text-link',
  'border-accent-border bg-accent-soft text-accent-ink',
  'border-warning/25 bg-warning-soft text-warning',
  'border-destructive/20 bg-danger-soft text-destructive',
  'border-border bg-surface-3 text-ink-soft'
]

export const tagToneClass = (tag) => {
  const key = String(tag ?? '')
  // FNV-1a keeps short CJK names from clustering on the same slot.
  let hash = 2166136261
  for (let i = 0; i < key.length; i += 1) {
    hash ^= key.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  hash ^= hash >>> 16
  hash = Math.imul(hash, 2246822507)
  hash ^= hash >>> 13
  return TAG_TONE_CLASSES[(hash >>> 0) % TAG_TONE_CLASSES.length]
}
