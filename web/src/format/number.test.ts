import { expect, it } from 'vitest'
import { formatLakh, parseNumber } from './number'

it('groups lakh style', () => {
  expect(formatLakh(1234567.5)).toBe('12,34,567.50')
  expect(formatLakh('1234567', 0)).toBe('12,34,567')
  expect(formatLakh(-100000)).toBe('-1,00,000.00')
})
it('empty and invalid give empty string', () => {
  expect(formatLakh(null)).toBe('')
  expect(formatLakh('')).toBe('')
  expect(formatLakh('abc')).toBe('')
})
it('parseNumber strips grouping commas', () => {
  expect(parseNumber('12,34,567.50')).toBe(1234567.5)
  expect(parseNumber(' 42 ')).toBe(42)
  expect(parseNumber('')).toBeNull()
  expect(parseNumber('x')).toBeNull()
})
