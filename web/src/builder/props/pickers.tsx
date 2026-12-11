import { useEffect, useState } from 'react'
import { MultiSelect, NativeSelect, TextInput } from '@mantine/core'
import { builderApi } from '../api'
import type { BuilderApp, Page } from '../types'

const opts = (values: string[], blank?: string) => [
  ...(blank === undefined ? [] : [{ value: '', label: blank }]),
  ...values.map((v) => ({ value: v, label: v })),
]
// Keep a stored value selectable even when it is not (or no longer) in the list.
const withCurrent = (values: string[], current: string) => (current && !values.includes(current) ? [...values, current] : values)

/** Loads once per mount; errors leave the list empty (the editor then still works with free text where offered). */
function useLoaded<T>(load: () => Promise<T[]>, deps: unknown[]): T[] {
  const [rows, setRows] = useState<T[]>([])
  useEffect(() => {
    let live = true
    load().then((r) => live && setRows(r), () => live && setRows([]))
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)
  return rows
}

interface PickerProps { label: string; value: string; onCommit(v: string): void }

export function TablePicker({ label, value, onCommit }: PickerProps) {
  const tables = useLoaded(() => builderApi.tables(), [])
  const names = withCurrent(tables.map((t) => t.name), value)
  return <NativeSelect label={label} data={opts(names, '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

/** Columns of `table`; free text while no table is known. */
export function ColumnPicker({ label, value, onCommit, table }: PickerProps & { table: string }) {
  const cols = useLoaded(() => (table ? builderApi.columns(table) : Promise.resolve([])), [table])
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  if (!table) {
    return <TextInput label={label} value={draft} onChange={(e) => setDraft(e.currentTarget.value)} onBlur={() => draft !== value && onCommit(draft)} />
  }
  const names = withCurrent(cols.map((c) => c.name), value)
  return <NativeSelect label={label} data={opts(names, '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

export function LovPicker({ label, value, onCommit, app }: PickerProps & { app: BuilderApp }) {
  const names = withCurrent(Object.keys(app.lovs ?? {}), value)
  return <NativeSelect label={label} data={opts(names, '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

export function AuthKeyPicker({ label, value, onCommit, app }: PickerProps & { app: BuilderApp }) {
  const names = withCurrent(app.auth_keys ?? [], value)
  return <NativeSelect label={label} data={opts(names, '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

export function PagePicker({ label, value, onCommit, app }: PickerProps & { app: BuilderApp }) {
  const nos = withCurrent((app.pages ?? []).map((p) => String(p.no)), value)
  const title = (n: string) => app.pages?.find((p) => String(p.no) === n)?.title
  const data = [{ value: '', label: '' }, ...nos.map((n) => ({ value: n, label: title(n) ? `${n} - ${title(n)}` : n }))]
  return <NativeSelect label={label} data={data} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

export const itemNames = (page: Page) => (page.items ?? []).map((i) => i.name)

export function ItemPicker({ label, value, onCommit, page }: PickerProps & { page: Page }) {
  return <NativeSelect label={label} data={opts(withCurrent(itemNames(page), value), '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

/** A multi-select over `names`, stored as an array. A comma-separated string value is read as a list. */
function NamesPicker({ label, value, onCommit, names }: { label: string; value: unknown; onCommit(v: string[]): void; names: string[] }) {
  const current = Array.isArray(value) ? value.map(String) : typeof value === 'string' ? value.split(/[,:]/).map((x) => x.trim()).filter(Boolean) : []
  return <MultiSelect label={label} data={[...new Set([...names, ...current])]} value={current} onChange={onCommit} searchable />
}

type ListPickerProps = { label: string; value: unknown; onCommit(v: string[]): void; page: Page }
export const ItemsPicker = ({ page, ...p }: ListPickerProps) => <NamesPicker {...p} names={itemNames(page)} />
export const RegionsPicker = ({ page, ...p }: ListPickerProps) => <NamesPicker {...p} names={(page.regions ?? []).map((r) => r.static_id)} />
export const ButtonsPicker = ({ page, ...p }: ListPickerProps) => <NamesPicker {...p} names={(page.buttons ?? []).map((b) => b.static_id)} />

export function ButtonPicker({ label, value, onCommit, page }: PickerProps & { page: Page }) {
  const names = withCurrent((page.buttons ?? []).map((b) => b.static_id), value)
  return <NativeSelect label={label} data={opts(names, '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}

/** Processes a dynamic action can run: the page's ajax processes. */
export function ProcessPicker({ label, value, onCommit, page }: PickerProps & { page: Page }) {
  const names = withCurrent((page.processes ?? []).filter((p) => p.point === 'ajax').map((p) => p.static_id), value)
  return <NativeSelect label={label} data={opts(names, '')} value={value} onChange={(e) => onCommit(e.currentTarget.value)} />
}
