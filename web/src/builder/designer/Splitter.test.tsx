import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { Splitter } from './Splitter'

it('Splitter reports pointer drags and arrow keys as pixel deltas', () => {
  const onDrag = vi.fn()
  render(<Splitter axis="x" label="Resize" testId="s" onDrag={onDrag} />)
  const s = screen.getByTestId('s')
  fireEvent.pointerDown(s, { clientX: 100, pointerId: 1 })
  fireEvent.pointerMove(s, { clientX: 130, pointerId: 1 })
  fireEvent.pointerMove(s, { clientX: 120, pointerId: 1 })
  fireEvent.pointerUp(s, { pointerId: 1 })
  fireEvent.pointerMove(s, { clientX: 200, pointerId: 1 }) // released: ignored
  expect(onDrag.mock.calls).toEqual([[30], [-10]])

  onDrag.mockClear()
  fireEvent.keyDown(s, { key: 'ArrowRight' })
  fireEvent.keyDown(s, { key: 'ArrowLeft', shiftKey: true })
  fireEvent.keyDown(s, { key: 'ArrowDown' }) // wrong axis
  expect(onDrag.mock.calls).toEqual([[10], [-40]])
})
