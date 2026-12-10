import { watch } from 'vue'
import { useColorMode, useStorage } from '@vueuse/core'
import {
  COLOR_THEMES,
  DEFAULT_COLOR_THEME_ID,
  getColorTheme
} from '../constants/colorThemes.js'

const STORAGE_KEY = 'color-theme'

let themeId = null
let initialized = false

const getThemeId = () => {
  if (!themeId) {
    themeId = useStorage(STORAGE_KEY, DEFAULT_COLOR_THEME_ID)
    // A stale id from an older build or hand-edited storage falls back to the default.
    if (!COLOR_THEMES.some((theme) => theme.id === themeId.value)) {
      themeId.value = DEFAULT_COLOR_THEME_ID
    }
  }
  return themeId
}

const round = (value) => Math.round(value * 10) / 10
const clamp = (value, min, max) => Math.min(max, Math.max(min, value))
const hsl = (h, s, l) => `${round(h)} ${round(s)}% ${round(l)}%`

const srgbToLinear = (value) =>
  value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4

const luminance = (hex) => {
  const value = hex.replace('#', '')
  const [r, g, b] = [0, 2, 4].map((i) =>
    srgbToLinear(parseInt(value.slice(i, i + 2), 16) / 255)
  )
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

// White text is only used when it reaches WCAG AA on the chosen primary; mid-tone
// greens and teals get a dark tinted foreground instead.
const primaryForeground = (primary, h, s) =>
  1.05 / (luminance(primary) + 0.05) >= 4.5
    ? '0 0% 100%'
    : hsl(h, clamp(s * 0.55, 18, 45), 12)

const hexToHsl = (hex) => {
  const value = hex.replace('#', '')
  const r = parseInt(value.slice(0, 2), 16) / 255
  const g = parseInt(value.slice(2, 4), 16) / 255
  const b = parseInt(value.slice(4, 6), 16) / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  const d = max - min
  if (d === 0) return [0, 0, l * 100]
  const s = d / (1 - Math.abs(2 * l - 1))
  let h
  if (max === r) h = ((g - b) / d) % 6
  else if (max === g) h = (b - r) / d + 2
  else h = (r - g) / d + 4
  return [(h * 60 + 360) % 360, s * 100, l * 100]
}

// Builds the CSS variables the UI reads for buttons, links, rings and accent
// surfaces. Light keeps the chosen primary; dark lifts it for contrast.
const themeVars = ({ primary, accent }, dark) => {
  const [h, s, l] = hexToHsl(primary)
  const [ah, as, al] = hexToHsl(accent)

  if (!dark) {
    const color = hsl(h, s, l)
    const foreground = primaryForeground(primary, h, s)
    // A dark foreground needs a lighter hover, otherwise darkening the surface
    // drops the text below AA.
    const hoverLightness = foreground === '0 0% 100%' ? clamp(l - 7, 10, 40) : clamp(l + 6, 0, 62)
    return {
      '--primary': color,
      '--primary-foreground': foreground,
      '--primary-hover': hsl(h, s, hoverLightness),
      '--primary-soft': hsl(h, clamp(s * 0.34, 16, 46), 93),
      '--primary-border': hsl(h, clamp(s * 0.3, 14, 40), 74),
      '--link': color,
      '--ring': color,
      '--sidebar-primary': color,
      '--sidebar-primary-foreground': foreground,
      '--sidebar-ring': color,
      '--accent-border': hsl(ah, clamp(as, 22, 60), clamp(al + 6, 60, 88)),
      '--accent-ink': hsl(ah, clamp(as, 25, 65), 30),
      '--accent-soft': hsl(ah, clamp(as * 1.1, 22, 65), 93)
    }
  }

  const darkLightness = clamp(Math.max(l, 58), 58, 74)
  const darkSaturation = clamp(s * 0.6, 30, 75)
  const color = hsl(h - 5, darkSaturation, darkLightness)
  const foreground = hsl(h, clamp(darkSaturation * 0.75, 20, 50), 9)
  return {
    '--primary': color,
    '--primary-foreground': foreground,
    '--primary-hover': hsl(h - 5, darkSaturation, clamp(darkLightness + 8, 0, 78)),
    '--primary-soft': hsl(h, clamp(darkSaturation * 0.85, 25, 55), 16),
    '--primary-border': hsl(h, clamp(darkSaturation * 0.7, 18, 45), 30),
    '--link': color,
    '--ring': color,
    '--sidebar-primary': color,
    '--sidebar-primary-foreground': foreground,
    '--sidebar-ring': color,
    '--accent-border': hsl(ah, clamp(as * 0.5, 12, 35), 28),
    '--accent-ink': hsl(ah, clamp(as * 0.9, 20, 60), 85),
    '--accent-soft': hsl(ah, clamp(as * 0.45, 12, 35), 19)
  }
}

const applyTheme = (id, dark) => {
  const vars = themeVars(getColorTheme(id), dark)
  const root = document.documentElement
  for (const [name, value] of Object.entries(vars)) {
    root.style.setProperty(name, value)
  }
}

// initColorTheme applies the stored palette once and keeps it in sync with the
// light/dark mode. Call it from the app root.
export const initColorTheme = () => {
  if (initialized || typeof document === 'undefined') return
  initialized = true
  const mode = useColorMode()
  watch(
    [getThemeId(), mode],
    ([id, value]) => applyTheme(id, value === 'dark'),
    { immediate: true }
  )
}

export const useColorTheme = () => {
  const selected = getThemeId()
  return {
    themes: COLOR_THEMES,
    themeId: selected,
    setTheme: (id) => {
      selected.value = getColorTheme(id).id
    }
  }
}

export { themeVars }
