import { expect, it } from 'vitest'
import { inSlot, slotOf } from './slots'

it('maps positions to bar and cell; empty and unknown mean the body', () => {
  expect(slotOf('top_left')).toEqual({ bar: 'top', cell: 'left' })
  expect(slotOf('bottom_center')).toEqual({ bar: 'bottom', cell: 'center' })
  expect(slotOf('top_right')).toEqual({ bar: 'top', cell: 'right' })
  expect(slotOf('')).toBeNull()
  expect(slotOf(undefined)).toBeNull()
  expect(slotOf('middle')).toBeNull()
  expect(inSlot({ position: 'bottom_right' })).toBe(true)
  expect(inSlot({})).toBe(false)
})
