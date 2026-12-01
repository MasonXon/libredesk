// @vitest-environment jsdom
import { afterEach, describe, expect, test } from 'vitest'
import { createApp } from 'vue'
import { createColumns } from './dataTableColumns'

const t = (key) => key
const columns = createColumns(t)

let app
let root

afterEach(() => {
  app?.unmount()
  root?.remove()
  app = undefined
  root = undefined
})

const redactionColumn = () => columns.find((column) => column.id === 'redaction_enabled')

const renderCell = (value) => {
  root = document.createElement('div')
  app = createApp({
    render: () => redactionColumn().cell({ row: { getValue: () => value } })
  })
  app.mount(root)
  return root.textContent
}

describe('Integrations table columns', () => {
  test('places redaction before updated_at', () => {
    const keys = columns.map((column) => column.accessorKey ?? column.id)
    expect(keys.indexOf('redaction_enabled')).toBe(keys.indexOf('updated_at') - 1)
  })

  test('renders enabled for redacted instances', () => {
    expect(renderCell(true)).toBe('globals.terms.enabled')
  })

  test('renders disabled for instances without redaction', () => {
    expect(renderCell(false)).toBe('globals.terms.disabled')
  })

  test.each([
    [true, true, true],
    [true, false, true],
    [false, true, true],
    [false, false, false]
  ])('enables the badge when rules=%s and AI=%s', (rules, ai, want) => {
    expect(
      redactionColumn().accessorFn({
        redaction_enabled: rules,
        ai_redaction_enabled: ai
      })
    ).toBe(want)
  })
})
