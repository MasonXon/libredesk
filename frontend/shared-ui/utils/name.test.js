import { describe, test, expect } from 'vitest'
import { countCharacters, isSingleCharacterName, nameSchema } from './name'

const mockT = (key) => key
const schema = nameSchema(mockT, { min: 2, max: 50, message: 'minmax' })

describe('countCharacters', () => {
  test('counts empty and missing values as zero', () => {
    expect(countCharacters('')).toBe(0)
    expect(countCharacters(undefined)).toBe(0)
    expect(countCharacters('   ')).toBe(0)
  })

  test('counts by code point', () => {
    expect(countCharacters('ab')).toBe(2)
    expect(countCharacters('岳')).toBe(1)
    expect(countCharacters('😀')).toBe(1)
  })
})

describe('isSingleCharacterName', () => {
  test('accepts a single CJK character', () => {
    expect(isSingleCharacterName('岳')).toBe(true)
    expect(isSingleCharacterName('あ')).toBe(true)
    expect(isSingleCharacterName('한')).toBe(true)
  })

  test('rejects single non CJK characters', () => {
    expect(isSingleCharacterName('J')).toBe(false)
    expect(isSingleCharacterName('1')).toBe(false)
    expect(isSingleCharacterName('😀')).toBe(false)
  })

  test('rejects more than one character', () => {
    expect(isSingleCharacterName('岳飞')).toBe(false)
  })
})

describe('nameSchema', () => {
  test('accepts a normal name', () => {
    expect(() => schema.parse('Agent')).not.toThrow()
  })

  test('accepts a single CJK character', () => {
    expect(() => schema.parse('岳')).not.toThrow()
  })

  test('rejects a single latin character', () => {
    expect(() => schema.parse('J')).toThrow()
  })

  test('rejects empty and missing values', () => {
    expect(() => schema.parse('')).toThrow()
    expect(() => schema.parse(undefined)).toThrow()
  })

  test('enforces the maximum length', () => {
    expect(() => schema.parse('a'.repeat(50))).not.toThrow()
    expect(() => schema.parse('a'.repeat(51))).toThrow()
  })
})
