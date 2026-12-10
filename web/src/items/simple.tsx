import { Checkbox, Image, PasswordInput, Switch, Text, TextInput, Textarea } from '@mantine/core'
import { formatValue } from '../format/format'
import { usePage } from '../render/PageView'
import type { ItemProps } from '../render/registry'
import { useItem } from './useItem'

export function TextItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  return <TextInput id={item.name} value={value} disabled={disabled} onChange={(e) => set(e.currentTarget.value)} />
}

export function PasswordItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  return <PasswordInput id={item.name} value={value} disabled={disabled} autoComplete="new-password" onChange={(e) => set(e.currentTarget.value)} />
}

export function TextareaItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  return <Textarea id={item.name} value={value} disabled={disabled} autosize minRows={3} onChange={(e) => set(e.currentTarget.value)} />
}

export function CheckboxItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  return (
    <Checkbox id={item.name} label={item.label} checked={value === 'Y'} disabled={disabled}
      onChange={(e) => set(e.currentTarget.checked ? 'Y' : 'N')} />
  )
}

export function SwitchItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  return (
    <Switch id={item.name} label={item.label} checked={value === 'Y'} disabled={disabled}
      onChange={(e) => set(e.currentTarget.checked ? 'Y' : 'N')} />
  )
}

export function DisplayOnlyItem({ item }: ItemProps) {
  const { value } = useItem(item)
  return <Text id={item.name} style={{ whiteSpace: 'pre-wrap' }}>{formatValue(value, item.format ?? '')}</Text>
}

export function DisplayImageItem({ item }: ItemProps) {
  const { ws } = usePage()
  const { value } = useItem(item)
  if (!value) return null
  return <Image id={item.name} src={`/api/w/${encodeURIComponent(ws)}/files/${encodeURIComponent(value)}`} alt={item.label} maw={400} />
}
