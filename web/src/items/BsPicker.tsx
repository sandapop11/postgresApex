import { useState } from 'react'
import { ActionIcon, Button, Group, Popover, SimpleGrid, Text, TextInput } from '@mantine/core'
import { BS_MONTHS, adToBs, bsMonthDays, bsMonthStartWeekday, bsToAd, bsToday } from '../format/nepali'

const WEEK = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa']
const pad = (n: number) => String(n).padStart(2, '0')

function safeBs(ad: string): [number, number, number] | null {
  if (!ad) return null
  try {
    const [y, m, d] = adToBs(ad).split('-').map(Number)
    return [y, m - 1, d]
  } catch { return null }
}

interface Props {
  id: string
  /** AD date, 'YYYY-MM-DD' (or longer ISO; only the first 10 chars are used). */
  value: string
  disabled?: boolean
  onChange: (ad: string) => void
}

/** BS date picker: a month grid built from nepali-date-converter. Stores AD, displays BS. */
export function BsPicker({ id, value, disabled, onChange }: Props) {
  const sel = safeBs(value.slice(0, 10))
  const [open, setOpen] = useState(false)
  const [view, setView] = useState<[number, number]>(() => {
    const b = sel ?? bsToday()
    return [b[0], b[1]]
  })
  const [vy, vm] = view

  const shift = (months: number) => {
    const t = vy * 12 + vm + months
    setView([Math.floor(t / 12), ((t % 12) + 12) % 12])
  }
  let days = 0
  let start = 0
  try { days = bsMonthDays(vy, vm); start = bsMonthStartWeekday(vy, vm) } catch { /* year outside the supported BS range */ }

  const pick = (d: number) => {
    onChange(bsToAd(`${vy}-${pad(vm + 1)}-${pad(d)}`))
    setOpen(false)
  }

  return (
    <Popover opened={open} onChange={setOpen} position="bottom-start" withinPortal={false} trapFocus>
      <Popover.Target>
        <div>
        <TextInput id={id} readOnly disabled={disabled} placeholder="YYYY-MM-DD (BS)" style={{ cursor: 'pointer' }}
          value={sel ? `${sel[0]}-${pad(sel[1] + 1)}-${pad(sel[2])}` : ''}
          onClick={() => {
            if (sel) setView([sel[0], sel[1]])
            setOpen((o) => !o)
          }} />
        </div>
      </Popover.Target>
      <Popover.Dropdown>
        <Group justify="space-between" mb="xs" wrap="nowrap">
          <ActionIcon variant="subtle" aria-label="Previous year" onClick={() => shift(-12)}>«</ActionIcon>
          <ActionIcon variant="subtle" aria-label="Previous month" onClick={() => shift(-1)}>‹</ActionIcon>
          <Text fw={500} size="sm" miw={110} ta="center">{BS_MONTHS[vm]} {vy}</Text>
          <ActionIcon variant="subtle" aria-label="Next month" onClick={() => shift(1)}>›</ActionIcon>
          <ActionIcon variant="subtle" aria-label="Next year" onClick={() => shift(12)}>»</ActionIcon>
        </Group>
        <SimpleGrid cols={7} spacing={2}>
          {WEEK.map((w) => <Text key={w} size="xs" c="dimmed" ta="center">{w}</Text>)}
          {Array.from({ length: start }, (_, i) => <span key={`b${i}`} />)}
          {Array.from({ length: days }, (_, i) => {
            const d = i + 1
            const on = !!sel && sel[0] === vy && sel[1] === vm && sel[2] === d
            return (
              <Button key={d} size="compact-sm" px={0} variant={on ? 'filled' : 'subtle'} aria-label={`BS ${vy}-${pad(vm + 1)}-${pad(d)}`}
                onClick={() => pick(d)}>{d}</Button>
            )
          })}
        </SimpleGrid>
      </Popover.Dropdown>
    </Popover>
  )
}
