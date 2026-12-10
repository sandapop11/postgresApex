import { expect, it } from 'vitest'
import { adToBs, bsToAd, bsMonthDays } from './nepali'
import { formatValue } from './format'

it('converts AD <-> BS', () => {
  expect(adToBs('2024-04-13')).toBe('2081-01-01')
  expect(bsToAd('2081-01-01')).toBe('2024-04-13')
  expect(adToBs('2024-04-13T10:30:00')).toBe('2081-01-01')
})
it('knows BS month lengths', () => {
  const n = bsMonthDays(2081, 1)
  expect(n).toBeGreaterThanOrEqual(29)
  expect(n).toBeLessThanOrEqual(32)
})
it('formatValue', () => {
  expect(formatValue(null, 'number')).toBe('')
  expect(formatValue(1234567.5, 'money')).toBe('12,34,567.50')
  expect(formatValue(1234567.5, 'number:0')).toBe('12,34,568')
  expect(formatValue(1234567, 'number')).toBe('12,34,567')
  expect(formatValue('2024-04-13', 'date')).toBe('2024-04-13')
  expect(formatValue('2024-04-13', 'date_bs')).toBe('2081-01-01')
  expect(formatValue('2024-04-13T10:30:00', 'datetime')).toBe('2024-04-13 10:30')
  expect(formatValue('x', '')).toBe('x')
  expect(formatValue('Open', 'badge')).toBe('Open')
})
