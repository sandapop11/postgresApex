/** Line icons (24×24, stroke = currentColor) for region and item types in the palette. */
type Shape = { d?: string; rects?: [number, number, number, number, number?][]; circles?: [number, number, number, boolean?][] }

const REGION: Record<string, Shape> = {
  static: { rects: [[5, 3, 14, 18, 2]], d: 'M9 8h6 M9 12h6 M9 16h4' },
  breadcrumb: { d: 'M3 12h4 M9 8l4 4-4 4 M15 8l4 4-4 4' },
  form: { rects: [[4, 4, 16, 16, 2]], d: 'M8 9h8 M8 13h8 M8 17h4' },
  report: { rects: [[3, 5, 18, 14, 1.5]], d: 'M3 10h18 M3 15h18 M9 10v9' },
  grid: { rects: [[3, 4, 18, 16, 1.5]], d: 'M3 9h18 M3 14h18 M9 4v16 M15 4v16' },
  chart: { d: 'M4 20h16 M7 17v-5 M12 17v-10 M17 17v-7' },
  json_form: {
    d: 'M8 4c-2 0-2 1-2 3v2c0 1-1 3-2 3 1 0 2 2 2 3v2c0 2 0 3 2 3 M16 4c2 0 2 1 2 3v2c0 1 1 3 2 3-1 0-2 2-2 3v2c0 2 0 3-2 3',
  },
}

const ITEM: Record<string, Shape> = {
  hidden: {
    d: 'M3 3l18 18 M10.6 10.6a2 2 0 0 0 2.8 2.8 M9.4 5.2A9 9 0 0 1 12 5c4 0 7.3 2.4 9 7-.6 1.5-1.4 2.8-2.4 3.8 M6.6 6.6C4.9 7.8 3.7 9.6 3 12c1.7 4.6 5 7 9 7 1.6 0 3.1-.4 4.4-1.1',
  },
  text: { rects: [[3, 7, 18, 10, 2]], d: 'M7 10v4' },
  textarea: { rects: [[3, 4, 18, 16, 2]], d: 'M7 8h10 M7 12h10 M15 20l5-5' },
  password: { rects: [[5, 11, 14, 10, 2]], d: 'M8 11V7a4 4 0 0 1 8 0v4', circles: [[12, 16, 1, true]] },
  file: { d: 'M12 16V4 M7 9l5-5 5 5 M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3' },
  display_image: { rects: [[3, 5, 18, 14, 2]], circles: [[8.5, 10, 1.5]], d: 'M21 16l-5-5-8 8' },
  display_only: { d: 'M5 6h14 M12 6v12 M9 18h6' },
  checkbox: { rects: [[4, 4, 16, 16, 3]], d: 'M8 12l3 3 5-6' },
  switch: { rects: [[2, 7, 20, 10, 5]], circles: [[17, 12, 3]] },
  radio: { circles: [[12, 12, 8], [12, 12, 3, true]] },
  checkbox_group: {
    rects: [[3, 4, 7, 7, 1.5], [3, 13, 7, 7, 1.5]],
    d: 'M5 7.5l1.5 1.5 2-2.5 M5 16.5l1.5 1.5 2-2.5 M13 7.5h8 M13 16.5h8',
  },
  multi_select: { rects: [[3, 6, 18, 12, 2], [6, 10, 5, 4, 1], [13, 10, 5, 4, 1]] },
  number: { d: 'M5 9h14 M5 15h14 M10 4l-2 16 M16 4l-2 16' },
  date: { rects: [[4, 5, 16, 16, 2]], d: 'M16 3v4 M8 3v4 M4 11h16' },
  select: { rects: [[3, 7, 18, 10, 2]], d: 'M14 11l2 2 2-2' },
  popup_lov: { circles: [[10, 10, 6]], d: 'M20 20l-5.5-5.5' },
}

const FALLBACK: Shape = { rects: [[4, 4, 16, 16, 2]] }

export function TypeIcon({ kind, type, size = 20 }: { kind: 'region' | 'item'; type: string; size?: number }) {
  const s = (kind === 'region' ? REGION : ITEM)[type] ?? FALLBACK
  return (
    <svg
      width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.75}
      strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" data-icon={`${kind}-${type}`}
    >
      {s.rects?.map(([x, y, w, h, r = 0], i) => <rect key={`r${i}`} x={x} y={y} width={w} height={h} rx={r} />)}
      {s.circles?.map(([cx, cy, r, filled], i) => <circle key={`c${i}`} cx={cx} cy={cy} r={r} fill={filled ? 'currentColor' : 'none'} />)}
      {s.d && <path d={s.d} />}
    </svg>
  )
}
