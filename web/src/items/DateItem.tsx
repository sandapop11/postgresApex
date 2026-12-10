import { Group, TextInput } from '@mantine/core'
import type { ItemProps } from '../render/registry'
import { BsPicker } from './BsPicker'
import { useItem } from './useItem'

/**
 * settings: {calendar: ad|bs|both, with_time}. Stores AD: 'YYYY-MM-DD', or 'YYYY-MM-DDTHH:mm' with with_time.
 * bs shows only the BS picker; both shows the BS picker plus the native AD input.
 */
export function DateItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  const cal = String(item.settings.calendar ?? 'ad')
  const withTime = item.settings.with_time === true
  const date = value.slice(0, 10)
  const time = value.length > 10 ? value.slice(11, 16) : ''
  const join = (d: string, t: string) => (d === '' ? '' : withTime ? `${d}T${t || '00:00'}` : d)

  const ad = withTime && cal === 'ad'
    ? <TextInput id={item.name} type="datetime-local" disabled={disabled} value={value.slice(0, 16)} onChange={(e) => set(e.currentTarget.value)} />
    : <TextInput id={cal === 'both' ? `${item.name}_ad` : item.name} type="date" disabled={disabled} value={date}
      aria-label={cal === 'both' ? `${item.label} (AD)` : undefined} onChange={(e) => set(join(e.currentTarget.value, time))} />

  if (cal !== 'bs' && cal !== 'both') return ad
  return (
    <Group align="flex-start" grow>
      <BsPicker id={item.name} value={date} disabled={disabled} onChange={(d) => set(join(d, time))} />
      {cal === 'both' && ad}
      {withTime && (
        <TextInput type="time" disabled={disabled} aria-label={`${item.label} time`} value={time}
          onChange={(e) => set(join(date, e.currentTarget.value))} />
      )}
    </Group>
  )
}
