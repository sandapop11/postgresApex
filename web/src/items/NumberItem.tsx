import { useState } from 'react'
import { TextInput } from '@mantine/core'
import { formatLakh, parseNumber } from '../format/number'
import type { ItemProps } from '../render/registry'
import { useItem } from './useItem'

/** settings: {decimals} (default 2). Shows lakh grouping when not focused; stores a plain number string. */
export function NumberItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  const decimals = Number.isInteger(item.settings.decimals) ? Number(item.settings.decimals) : 2
  const [editing, setEditing] = useState(false)
  const [text, setText] = useState('')
  return (
    <TextInput id={item.name} inputMode="decimal" disabled={disabled} styles={{ input: { textAlign: 'right' } }}
      value={editing ? text : formatLakh(value, decimals)}
      onFocus={() => { setText(value); setEditing(true) }}
      onChange={(e) => {
        const t = e.currentTarget.value
        setText(t)
        const clean = t.replace(/,/g, '').trim()
        set(parseNumber(clean) === null ? '' : clean)
      }}
      onBlur={() => setEditing(false)} />
  )
}
