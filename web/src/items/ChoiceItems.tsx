import { Checkbox, Group, MultiSelect, Radio, Select, Text } from '@mantine/core'
import type { ItemProps } from '../render/registry'
import { joinMulti, splitMulti, useItem, useLovOptions } from './useItem'

const LovError = ({ error }: { error: string }) => (error ? <Text size="xs" c="red" role="alert">{error}</Text> : null)

const toData = (rows: { display: string; return: string }[]) => rows.map((r) => ({ value: r.return, label: r.display }))

export function SelectItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  const { rows, loading, error } = useLovOptions(item)
  return (
    <>
    <Select id={item.name} data={toData(rows)} value={value === '' ? null : value} searchable clearable={!item.required}
      disabled={disabled} placeholder={loading ? 'Loading...' : undefined} nothingFoundMessage="No matches"
      onChange={(v) => set(v ?? '')} />
    <LovError error={error} />
    </>
  )
}

export function MultiSelectItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  const { rows, error } = useLovOptions(item)
  return (
    <>
      <MultiSelect id={item.name} data={toData(rows)} value={splitMulti(value)} searchable disabled={disabled}
        onChange={(v) => set(joinMulti(v))} />
      <LovError error={error} />
    </>
  )
}

export function RadioItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  const { rows, error } = useLovOptions(item)
  return (
    <>
    <Radio.Group id={item.name} value={value} onChange={set}>
      <Group mt={4}>{rows.map((r) => <Radio key={r.return} value={r.return} label={r.display} disabled={disabled} />)}</Group>
    </Radio.Group>
    <LovError error={error} />
    </>
  )
}

export function CheckboxGroupItem({ item }: ItemProps) {
  const { value, set, disabled } = useItem(item)
  const { rows, error } = useLovOptions(item)
  return (
    <>
    <Checkbox.Group id={item.name} value={splitMulti(value)} onChange={(v) => set(joinMulti(v))}>
      <Group mt={4}>{rows.map((r) => <Checkbox key={r.return} value={r.return} label={r.display} disabled={disabled} />)}</Group>
    </Checkbox.Group>
    <LovError error={error} />
    </>
  )
}
