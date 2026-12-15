import { useEffect, useState, type Dispatch } from 'react'
import { Checkbox, Code, Input, NativeSelect, NumberInput, Stack, Text, Textarea, TextInput } from '@mantine/core'
import { SqlEditor } from '../editors/SqlEditor'
import { POSITION_CHOICES } from '../../render/slots'
import { CodeField } from './CodeField'
import { FileListField } from './FileListField'
import type { DesignerAction, DesignerState, Kind, Sel } from '../state/designer'
import type { BuilderApp, Condition, Nav, Page } from '../types'
import type { Field } from './fields'
import { DaActionsField } from './DaActionsField'
import {
  AuthKeyPicker, ButtonPicker, ButtonsPicker, ColumnPicker, ItemPicker, ItemsPicker, LovPicker, PagePicker, ProcessPicker, RegionsPicker,
  TablePicker,
} from './pickers'
import { propertySchemas } from './schema'

type Bag = Record<string, unknown>
const COLL: Record<Exclude<Kind, 'page'>, keyof Page> = {
  region: 'regions', item: 'items', button: 'buttons', process: 'processes', validation: 'validations',
  computation: 'computations', da: 'dynamic_actions',
}
const idKey = (k: Kind) => (k === 'item' ? 'name' : 'static_id')

function find(page: Page, sel: Sel): Bag | undefined {
  if (sel.kind === 'page') return page as unknown as Bag
  return ((page[COLL[sel.kind]] ?? []) as unknown as Bag[]).find((c) => c[idKey(sel.kind)] === sel.id)
}

const str = (v: unknown) => (v == null ? '' : String(v))
/** The table a component's column pickers refer to: its own, or (items) that of the region they sit in. */
function tableOf(c: Bag | undefined): string {
  if (!c) return ''
  const settings = (c.settings ?? {}) as Bag
  return str(settings.table) || (c.source_type === 'table' ? str(c.source) : '')
}
function tableFor(comp: Bag, kind: Kind, page: Page): string {
  if (kind === 'item') {
    const region = (page.regions ?? []).find((r) => r.static_id === comp.region_static_id)
    return tableOf(region as unknown as Bag)
  }
  return tableOf(comp)
}

/** Text-like input that keeps a local draft and commits on blur / Enter (every commit is one undo step). */
function Draft({ label, value, onCommit, kind }: { label: string; value: string; onCommit(v: string): void; kind: 'text' | 'textarea' }) {
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  const commit = () => draft !== value && onCommit(draft)
  const common = { label, value: draft, onChange: (e: { currentTarget: { value: string } }) => setDraft(e.currentTarget.value), onBlur: commit }
  return kind === 'textarea'
    ? <Textarea {...common} autosize minRows={2} />
    : <TextInput {...common} onKeyDown={(e) => e.key === 'Enter' && commit()} />
}

function NumberDraft({ label, value, onCommit }: { label: string; value: unknown; onCommit(v: number | undefined): void }) {
  const [draft, setDraft] = useState<string | number>(value == null ? '' : (value as number))
  useEffect(() => setDraft(value == null ? '' : (value as number)), [value])
  const commit = () => {
    const next = draft === '' ? undefined : Number(draft)
    if (next !== value && !(next === undefined && value == null)) onCommit(next)
  }
  return <NumberInput label={label} value={draft} onChange={setDraft} onBlur={commit} onKeyDown={(e) => e.key === 'Enter' && commit()} />
}

function JsonField({ label, value, onCommit }: { label: string; value: unknown; onCommit(v: unknown): void }) {
  const text = value === undefined || value === null ? '' : JSON.stringify(value, null, 1)
  const [draft, setDraft] = useState(text)
  const [error, setError] = useState('')
  useEffect(() => { setDraft(text); setError('') }, [text])
  function commit() {
    if (draft === text) return
    if (draft.trim() === '') { setError(''); onCommit(undefined); return }
    try {
      onCommit(JSON.parse(draft))
      setError('')
    } catch (e) {
      setError(`Invalid JSON: ${e instanceof Error ? e.message : String(e)}`)
    }
  }
  return <Textarea label={label} value={draft} error={error || undefined} autosize minRows={2} styles={{ input: { fontFamily: 'monospace' } }}
    onChange={(e) => setDraft(e.currentTarget.value)} onBlur={commit} />
}

const CONDITION_TYPES = ['always', 'button', 'item_not_null', 'item_null', 'item_equals', 'sql_exists']
function ConditionField({ label, value, onCommit }: { label: string; value: Condition | null | undefined; onCommit(v: Condition | null): void }) {
  const type = value?.type ?? 'always'
  const make = (t: string, v?: string, sql?: string): Condition | null =>
    t === 'always' ? null : { type: t, ...(v ? { value: v } : {}), ...(sql ? { sql } : {}) }
  return (
    <Stack gap={4}>
      <NativeSelect label={label} data={CONDITION_TYPES} value={type} onChange={(e) => onCommit(make(e.currentTarget.value, value?.value, value?.sql))} />
      {type === 'sql_exists'
        ? <Draft label={`${label} SQL`} kind="textarea" value={value?.sql ?? ''} onCommit={(v) => onCommit(make(type, value?.value, v))} />
        : type !== 'always' && <Draft label={`${label} value`} kind="text" value={value?.value ?? ''} onCommit={(v) => onCommit(make(type, v, value?.sql))} />}
    </Stack>
  )
}

const itemsText = (items?: Record<string, string>) => Object.entries(items ?? {}).map(([k, v]) => `${k}=${v}`).join('\n')
function NavField({ label, value, onCommit, app }: { label: string; value: Nav | null | undefined; onCommit(v: Nav | null): void; app: BuilderApp }) {
  const n = value ?? {}
  const make = (patch: Nav): Nav | null => {
    const m: Nav = { ...n, ...patch }
    for (const k of Object.keys(m) as (keyof Nav)[]) {
      const v = m[k]
      if (v === undefined || v === '' || v === false || (k === 'items' && Object.keys(v as object).length === 0)) delete m[k]
    }
    return Object.keys(m).length ? m : null
  }
  const parseItems = (t: string) =>
    Object.fromEntries(t.split('\n').map((l) => l.trim()).filter(Boolean).map((l) => {
      const i = l.indexOf('=')
      return i < 0 ? [l, ''] : [l.slice(0, i).trim(), l.slice(i + 1)]
    }))
  return (
    <Input.Wrapper label={label}>
      <Stack gap={4}>
        <PagePicker label="Page" value={str(n.page)} app={app} onCommit={(v) => onCommit(make({ page: v === '' ? undefined : Number(v) }))} />
        <Draft label="URL" kind="text" value={n.url ?? ''} onCommit={(v) => onCommit(make({ url: v }))} />
        <Draft label="Items (ITEM=value per line)" kind="textarea" value={itemsText(n.items)} onCommit={(v) => onCommit(make({ items: parseItems(v) }))} />
        <Checkbox label="Clear cache" checked={n.clear_cache === true} onChange={(e) => onCommit(make({ clear_cache: e.currentTarget.checked }))} />
      </Stack>
    </Input.Wrapper>
  )
}

interface Ctx { comp: Bag; kind: Kind; page: Page; app: BuilderApp }

function FieldEditor({ field, value, commit, ctx }: { field: Field; value: unknown; commit(v: unknown): void; ctx: Ctx }) {
  const { label } = field
  const text = str(value)
  const setText = (v: string) => commit(v === '' ? undefined : v)
  let kind = field.kind
  if (field.key === 'source' && !field.inSettings) {
    // The source editor follows the component's source_type.
    const t = str(ctx.comp.source_type)
    if (t === 'table') kind = 'table'
    else if (t === 'column') kind = 'column'
    else if (t === 'static') kind = 'text'
    else if (t === 'sql') kind = 'sql'
    else return null
  }
  switch (kind) {
    case 'text':
    case 'textarea':
      return <Draft label={label} kind={kind} value={text} onCommit={setText} />
    case 'number':
      return <NumberDraft label={label} value={value} onCommit={commit} />
    case 'bool':
      return <Checkbox label={label} checked={value === undefined ? field.default === true : value === true} onChange={(e) => commit(e.currentTarget.checked)} />
    case 'select':
      return <NativeSelect label={label} data={(field.options ?? []).concat(text && !field.options?.includes(text) ? [text] : [])} value={text} onChange={(e) => commit(e.currentTarget.value || undefined)} />
    case 'position':
      return <NativeSelect label={label} data={POSITION_CHOICES.concat(text && !POSITION_CHOICES.some((c) => c.value === text) ? [{ value: text, label: text }] : [])}
        value={text} onChange={(e) => commit(e.currentTarget.value || undefined)} />
    case 'span':
      return <NativeSelect label={label} data={[{ value: '', label: 'default' }, ...Array.from({ length: 12 }, (_, i) => String(i + 1))]} value={text}
        onChange={(e) => commit(e.currentTarget.value === '' ? undefined : Number(e.currentTarget.value))} />
    case 'sql':
      return <SqlField label={label} value={text} onCommit={setText} />
    case 'table':
      return <TablePicker label={label} value={text} onCommit={setText} />
    case 'column':
      return <ColumnPicker label={label} value={text} onCommit={setText} table={tableFor(ctx.comp, ctx.kind, ctx.page)} />
    case 'lov':
      return <LovPicker label={label} value={text} onCommit={setText} app={ctx.app} />
    case 'item':
      return <ItemPicker label={label} value={text} onCommit={setText} page={ctx.page} />
    case 'items':
      return <ItemsPicker label={label} value={value} onCommit={(v) => commit(v.length ? v : undefined)} page={ctx.page} />
    case 'page':
      return <PagePicker label={label} value={text} onCommit={(v) => commit(v === '' ? undefined : Number(v))} app={ctx.app} />
    case 'authkey':
      return <AuthKeyPicker label={label} value={text} onCommit={setText} app={ctx.app} />
    case 'condition':
      return <ConditionField label={label} value={value as Condition | null | undefined} onCommit={commit} />
    case 'nav':
      return <NavField label={label} value={value as Nav | null | undefined} onCommit={commit} app={ctx.app} />
    case 'json':
      return <JsonField label={label} value={value} onCommit={commit} />
    case 'regions':
      return <RegionsPicker label={label} value={value} onCommit={(v) => commit(v.length ? v : undefined)} page={ctx.page} />
    case 'buttons':
      return <ButtonsPicker label={label} value={value} onCommit={(v) => commit(v.length ? v : undefined)} page={ctx.page} />
    case 'button':
      return <ButtonPicker label={label} value={text} onCommit={setText} page={ctx.page} />
    case 'process':
      return <ProcessPicker label={label} value={text} onCommit={setText} page={ctx.page} />
    case 'js':
    case 'css':
      return <CodeDraft label={label} language={kind} value={text} onCommit={setText} />
    case 'filelist':
      return <FileListField label={label} value={Array.isArray(value) ? (value as string[]) : []} onChange={(v) => commit(v.length ? v : undefined)} />
    case 'daactions':
      return <DaActionsField label={label} value={value} onCommit={commit}
        renderField={(f, v, c, key) => <FieldEditor key={key} field={f} value={v} commit={c} ctx={ctx} />} />
  }
}

function CodeDraft({ label, language, value, onCommit }: { label: string; language: 'js' | 'css'; value: string; onCommit(v: string): void }) {
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  return <CodeField label={label} language={language} value={draft} onChange={setDraft} onBlur={() => draft !== value && onCommit(draft)} />
}

function SqlField({ label, value, onCommit }: { label: string; value: string; onCommit(v: string): void }) {
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  return (
    <Input.Wrapper label={label}>
      <SqlEditor value={draft} onChange={setDraft} onBlur={() => draft !== value && onCommit(draft)} />
    </Input.Wrapper>
  )
}

/** Edits the selected component from `propertySchemas`: the kind's common fields plus those of its type (DA: event). */
export function PropertyPanel({ state, dispatch, app }: { state: DesignerState; dispatch: Dispatch<DesignerAction>; app: BuilderApp }) {
  const sel = state.selected
  const comp = sel ? find(state.page, sel) : undefined
  if (!sel || !comp) return <Text size="sm" c="dimmed">Select a component to edit its properties.</Text>

  const schema = propertySchemas[sel.kind]
  const typeKey = sel.kind === 'da' ? str(comp.event) : sel.kind === 'button' ? '' : str(comp.type)
  const fields = [...schema.common, ...(schema.byType[typeKey] ?? [])]
  const settings = (comp.settings ?? {}) as Bag
  const known = new Set(fields.filter((x) => x.inSettings).map((x) => x.key))
  const other = Object.entries(settings).filter(([k]) => !known.has(k))
  const ctx: Ctx = { comp, kind: sel.kind, page: state.page, app }

  const update = (field: Field, v: unknown) => {
    if (field.key === idKey(sel.kind) && !field.inSettings && (v === undefined || v === '')) return // an id cannot be blanked
    if (sel.kind === 'page' && field.key === 'no' && !(Number.isInteger(v) && (v as number) > 0)) return // nor the page number
    dispatch({ type: 'update', sel, patch: field.inSettings ? { settings: { [field.key]: v } } : { [field.key]: v } })
  }

  return (
    <Stack gap="xs" key={`${sel.kind}:${sel.id}`}>
      <Text fw={600} size="sm" tt="capitalize">{sel.kind === 'da' ? 'Dynamic action' : sel.kind}{sel.id ? `: ${sel.id}` : ''}</Text>
      {fields.map((field) => (
        <FieldEditor key={(field.inSettings ? 's.' : '') + field.key} field={field} ctx={ctx} commit={(v) => update(field, v)}
          value={field.inSettings ? settings[field.key] : comp[field.key]} />
      ))}
      {other.length > 0 && (
        <Stack gap={2}>
          <Text size="xs" fw={600}>Other settings</Text>
          <Text size="xs" c="dimmed">Edit these in YAML.</Text>
          {other.map(([k, v]) => <Code key={k} block>{`${k}: ${JSON.stringify(v)}`}</Code>)}
        </Stack>
      )}
    </Stack>
  )
}
