const NON_GENERAL_SETTING_KEYS = new Set([
  'app.force_2fa_enforced_at',
  'app.version',
  'app.update',
  'app.restart_required'
])

export const buildGeneralPayload = (settings, overrides = {}) => {
  if (!settings || Object.keys(settings).length === 0) return null

  const payload = {}
  for (const [key, value] of Object.entries(settings)) {
    if (key.startsWith('app.') && !NON_GENERAL_SETTING_KEYS.has(key)) {
      payload[key] = value
    }
  }

  if (Object.keys(payload).length === 0) return null

  return { ...payload, ...overrides }
}
