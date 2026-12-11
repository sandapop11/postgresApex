import { expect, test } from 'vitest'
import { layoutItems } from './itemLayout'

const mk = (s?: number, nr?: boolean) => ({ col_span: s, new_row: nr })

test('default span from columns', () => {
  expect(layoutItems([mk(), mk(), mk()], 2).map((r) => r.map((c) => c.span))).toEqual([[6, 6], [6]])
  expect(layoutItems([mk()], 5)[0][0].span).toBe(2)
})
test('explicit span wraps when it does not fit', () => {
  expect(layoutItems([mk(8), mk(6), mk(4)], 2).map((r) => r.map((c) => c.span))).toEqual([[8], [6, 4]])
})
test('new_row forces a break', () => {
  expect(layoutItems([mk(3), mk(3, true)], 2).length).toBe(2)
})
test('first item new_row does not create an empty row', () => {
  expect(layoutItems([mk(3, true)], 2)).toHaveLength(1)
})
