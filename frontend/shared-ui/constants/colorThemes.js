// User-selectable accent palettes. Each theme pairs a primary color with an
// accent color; light and dark mode derive their own shades from these.
export const COLOR_THEMES = [
  { id: 'sage', primary: '#5DAA80', accent: '#F2F9F2' },
  { id: 'evergreen', primary: '#009C75', accent: '#DEC3A8' },
  { id: 'forest', primary: '#12502B', accent: '#D46A40' },
  { id: 'emerald', primary: '#01795D', accent: '#F5D75B' },
  { id: 'jade', primary: '#018C89', accent: '#B89076' },
  { id: 'pine', primary: '#1F6461', accent: '#FFBF51' },
  { id: 'indigo', primary: '#2A2E77', accent: '#F4A487' },
  { id: 'lagoon', primary: '#108B96', accent: '#F2D791' },
  { id: 'plum', primary: '#4F3173', accent: '#F2D1E2' },
  { id: 'slate', primary: '#31475D', accent: '#FFAFA8' },
  { id: 'navy', primary: '#0E3265', accent: '#E9C30A' }
]

export const DEFAULT_COLOR_THEME_ID = 'evergreen'

export const getColorTheme = (id) =>
  COLOR_THEMES.find((theme) => theme.id === id) ??
  COLOR_THEMES.find((theme) => theme.id === DEFAULT_COLOR_THEME_ID)
