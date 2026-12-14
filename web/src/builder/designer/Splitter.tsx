import { useRef, useState } from 'react'

/**
 * A drag handle between two panels. `axis="x"` sits between columns and resizes widths; `axis="y"` sits between
 * rows and resizes heights. onDrag gets the pointer movement since the last call, in pixels.
 */
export function Splitter({ axis, onDrag, label, testId, style }: {
  axis: 'x' | 'y'
  onDrag(delta: number): void
  label: string
  testId?: string
  style?: React.CSSProperties
}) {
  const last = useRef<number | null>(null)
  const [active, setActive] = useState(false)
  const pos = (e: React.PointerEvent) => (axis === 'x' ? e.clientX : e.clientY)
  return (
    <div
      role="separator" aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'} aria-label={label} tabIndex={0}
      data-testid={testId}
      onPointerDown={(e) => {
        e.preventDefault()
        e.currentTarget.setPointerCapture?.(e.pointerId)
        last.current = pos(e)
        setActive(true)
      }}
      onPointerMove={(e) => {
        if (last.current === null) return
        const p = pos(e)
        onDrag(p - last.current)
        last.current = p
      }}
      onPointerUp={() => { last.current = null; setActive(false) }}
      onPointerCancel={() => { last.current = null; setActive(false) }}
      onKeyDown={(e) => {
        const step = e.shiftKey ? 40 : 10
        const back = axis === 'x' ? 'ArrowLeft' : 'ArrowUp'
        const fwd = axis === 'x' ? 'ArrowRight' : 'ArrowDown'
        if (e.key === back) { e.preventDefault(); onDrag(-step) }
        if (e.key === fwd) { e.preventDefault(); onDrag(step) }
      }}
      style={{
        cursor: axis === 'x' ? 'col-resize' : 'row-resize',
        alignSelf: 'stretch',
        touchAction: 'none',
        borderRadius: 3,
        background: active ? 'var(--mantine-primary-color-filled)' : 'var(--mantine-color-default-border)',
        ...(axis === 'x' ? { width: 4, minHeight: 40 } : { height: 4 }),
        ...style,
      }}
    />
  )
}
