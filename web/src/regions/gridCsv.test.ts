import { expect, it } from 'vitest'
import { csvCell, toCsv } from './gridCsv'

it('quotes per RFC 4180', () => {
  expect(csvCell('a,b')).toBe('"a,b"')
  expect(csvCell('say "hi"')).toBe('"say ""hi"""')
  expect(csvCell('l1\nl2')).toBe('"l1\nl2"')
  expect(csvCell(null)).toBe('')
})

it('neutralizes formula injection but not plain numbers', () => {
  for (const s of ['=1+1', '+cmd', '-cmd', '@SUM(A1)', '\tx', '\rx']) expect(csvCell(s).replace(/^"/, '')[0]).toBe("'")
  expect(csvCell("-5")).toBe('-5')
  expect(csvCell('-1234.50')).toBe('-1234.50')
  expect(csvCell(-5)).toBe('-5')
  expect(csvCell('-5abc')).toBe("'-5abc")
  expect(csvCell('+5')).toBe("'+5")
})

it('builds a CRLF-terminated csv', () => {
  expect(toCsv(['a', 'b'], [['x', 1], ['=y', null]])).toBe("a,b\r\nx,1\r\n'=y,\r\n")
})
