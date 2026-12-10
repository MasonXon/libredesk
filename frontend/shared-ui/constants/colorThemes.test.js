import { describe, expect, it } from 'vitest'
import { COLOR_THEMES, DEFAULT_COLOR_THEME_ID, getColorTheme } from './colorThemes.js'
import { themeVars } from '../composables/useColorTheme.js'

describe('color themes', () => {
  it('keeps unique ids and hex pairs', () => {
    const ids = COLOR_THEMES.map((theme) => theme.id)
    expect(new Set(ids).size).toBe(ids.length)
    for (const theme of COLOR_THEMES) {
      expect(theme.primary).toMatch(/^#[0-9A-F]{6}$/)
      expect(theme.accent).toMatch(/^#[0-9A-F]{6}$/)
    }
  })

  it('uses the requested default theme', () => {
    expect(getColorTheme(DEFAULT_COLOR_THEME_ID)).toMatchObject({
      primary: '#009C75',
      accent: '#DEC3A8'
    })
    expect(getColorTheme('missing')).toBe(getColorTheme(DEFAULT_COLOR_THEME_ID))
  })

  it('derives light and dark variables from the pair', () => {
    const theme = getColorTheme(DEFAULT_COLOR_THEME_ID)
    const light = themeVars(theme, false)
    const dark = themeVars(theme, true)

    expect(light['--primary']).toBe('165 100% 30.6%')
    expect(light['--link']).toBe(light['--primary'])
    expect(light['--ring']).toBe(light['--primary'])
    // #009C75 cannot carry white text at AA, so the foreground is tinted dark.
    expect(light['--primary-foreground']).toBe('165 45% 12%')
    expect(
      themeVars({ primary: '#12502B', accent: '#D46A40' }, false)['--primary-foreground']
    ).toBe('0 0% 100%')
    expect(dark['--primary']).not.toBe(light['--primary'])
    expect(dark['--primary-foreground']).not.toBe(light['--primary-foreground'])
    for (const value of Object.values(light)) {
      expect(value).toMatch(/^\d+(\.\d+)? \d+(\.\d+)?% \d+(\.\d+)?%$/)
    }
  })
})
