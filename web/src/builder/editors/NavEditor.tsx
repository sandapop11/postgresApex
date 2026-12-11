import { Alert, Button, Group, Loader, NativeSelect, Paper, Stack, Text, TextInput, Title } from '@mantine/core'
import { DndContext, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from '@dnd-kit/core'
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import type { RegionProps } from '../../render/registry'
import { builderApi } from '../api'
import { SaveDialogs } from '../designer/SaveBar'
import type { BuilderApp, Nav, NavEntry, PageInfo } from '../types'
import { useAppDoc } from './appDoc'

const pickNav = (app: BuilderApp): NavEntry[] => app.nav ?? []

/** Smallest unused `nav<n>` static id. */
export function newNavId(nav: NavEntry[]): string {
  const used = new Set(nav.map((n) => n.static_id))
  let n = 1
  while (used.has(`nav${n}`)) n++
  return `nav${n}`
}

/** `seq` 10, 20, ... in list order. */
export const renumber = (nav: NavEntry[]): NavEntry[] => nav.map((n, i) => ({ ...n, seq: (i + 1) * 10 }))

type Kind = 'none' | 'page' | 'url'
const kindOf = (t?: Nav | null): Kind => (t?.url !== undefined ? 'url' : t?.page !== undefined ? 'page' : 'none')

/** static ids of `id` and everything below it. */
export function subtreeIds(nav: NavEntry[], id: string): Set<string> {
  const out = new Set([id])
  for (let grew = true; grew;) {
    grew = false
    for (const n of nav) if (n.parent_static_id && out.has(n.parent_static_id) && !out.has(n.static_id)) { out.add(n.static_id); grew = true }
  }
  return out
}

/** The first problem that blocks saving (missing parent, parent cycle, empty label), or ''. */
export function navProblem(nav: NavEntry[]): string {
  const ids = new Set(nav.map((n) => n.static_id))
  for (const n of nav) {
    if (n.label.trim() === '') return 'Every entry needs a label.'
    const p = n.parent_static_id ?? ''
    if (p === '') continue
    if (!ids.has(p)) return `Entry ${n.static_id} has a parent (${p}) that does not exist.`
    const seen = new Set([n.static_id])
    for (let cur: string = p; cur !== ''; cur = nav.find((x) => x.static_id === cur)?.parent_static_id ?? '') {
      if (seen.has(cur)) return `Entry ${n.static_id} is part of a parent cycle.`
      seen.add(cur)
    }
  }
  return ''
}

function Row({ entry, nav, pages, authKeys, index, onChange, onRemove, onMove }: {
  entry: NavEntry; nav: NavEntry[]; pages: PageInfo[]; authKeys: string[]; index: number
  onChange(p: Partial<NavEntry>): void; onRemove(): void; onMove(to: number): void
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id: entry.static_id })
  const kind = kindOf(entry.target)
  const sid = entry.static_id
  const setKind = (k: Kind) => onChange({ target: k === 'none' ? null : k === 'page' ? { page: pages[0]?.no ?? 1 } : { url: '' } })
  return (
    <Paper withBorder p="xs" ref={setNodeRef} style={{ transform: transform ? `translate3d(${transform.x}px, ${transform.y}px, 0)` : undefined, transition }}>
      <Group align="flex-end" wrap="wrap" gap="xs">
        <Button size="compact-sm" variant="subtle" aria-label={`Drag ${sid}`} {...attributes} {...listeners}>::</Button>
        <Text size="xs" c="dimmed" w={50}>{sid}</Text>
        <TextInput label="Label" aria-label={`Label ${sid}`} value={entry.label} onChange={(e) => onChange({ label: e.currentTarget.value })} />
        <TextInput label="Icon" aria-label={`Icon ${sid}`} w={90} value={entry.icon ?? ''} onChange={(e) => onChange({ icon: e.currentTarget.value })} />
        <NativeSelect label="Target" aria-label={`Target ${sid}`} data={[{ value: 'none', label: '(none)' }, { value: 'page', label: 'Page' }, { value: 'url', label: 'URL' }]}
          value={kind} onChange={(e) => setKind(e.currentTarget.value as Kind)} />
        {kind === 'page' && (
          <NativeSelect label="Page" aria-label={`Page ${sid}`} data={pages.map((p) => ({ value: String(p.no), label: `${p.no} ${p.title || p.alias}` }))}
            value={String(entry.target?.page ?? '')} onChange={(e) => onChange({ target: { ...entry.target, page: Number(e.currentTarget.value) } })} />
        )}
        {kind === 'url' && (
          <TextInput label="URL" aria-label={`URL ${sid}`} value={entry.target?.url ?? ''} onChange={(e) => onChange({ target: { url: e.currentTarget.value } })} />
        )}
        <NativeSelect label="Parent" aria-label={`Parent ${sid}`} data={[{ value: '', label: '(top level)' }, ...nav.filter((n) => !subtreeIds(nav, sid).has(n.static_id)).map((n) => ({ value: n.static_id, label: n.static_id }))]}
          value={entry.parent_static_id ?? ''} onChange={(e) => onChange({ parent_static_id: e.currentTarget.value })} />
        <NativeSelect label="Auth key" aria-label={`Auth key ${sid}`} data={['', ...authKeys]} value={entry.auth_key ?? ''} onChange={(e) => onChange({ auth_key: e.currentTarget.value })} />
        <Button size="compact-sm" variant="default" aria-label={`Move ${sid} up`} disabled={index === 0} onClick={() => onMove(index - 1)}>Up</Button>
        <Button size="compact-sm" variant="default" aria-label={`Move ${sid} down`} disabled={index === nav.length - 1} onClick={() => onMove(index + 1)}>Down</Button>
        <Button size="compact-sm" variant="default" color="red" aria-label={`Remove ${sid}`} onClick={onRemove}>Remove</Button>
      </Group>
    </Paper>
  )
}

/** Navigation editor of the builder app: ordered list, drag (or Up/Down) to reorder; saving renumbers `seq` 10, 20, ... */
export default function NavEditor({ region }: RegionProps) {
  const doc = useAppDoc(pickNav, (nav, hash) => builderApi.saveNav(nav, hash), 'Navigation')
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }))
  const nav = doc.draft
  if (doc.app.isError) return <Alert color="red">{doc.app.error.message}</Alert>
  if (!nav || !doc.app.data) return <Loader size="sm" />
  const { pages, auth_keys } = doc.app.data

  const change = (i: number, p: Partial<NavEntry>) => doc.setDraft(nav.map((n, j) => (j === i ? { ...n, ...p } : n)))
  const move = (from: number, to: number) => { if (to >= 0 && to < nav.length) doc.setDraft(arrayMove(nav, from, to)) }
  const remove = (i: number) => {
    const sid = nav[i].static_id
    doc.setDraft(nav.filter((_, j) => j !== i).map((n) => (n.parent_static_id === sid ? { ...n, parent_static_id: '' } : n)))
  }
  const onDragEnd = (e: DragEndEvent) => {
    if (!e.over || e.active.id === e.over.id) return
    move(nav.findIndex((n) => n.static_id === e.active.id), nav.findIndex((n) => n.static_id === e.over!.id))
  }
  const problem = navProblem(nav)

  return (
    <Paper withBorder p="md">
      <Group justify="space-between" mb="xs">
        <Title order={4}>{region.title || 'Navigation'}</Title>
        <Group gap="xs">
          <Button variant="default" onClick={() => doc.setDraft([...nav, { static_id: newNavId(nav), label: 'New entry', target: null }])}>Add entry</Button>
          <Button disabled={!doc.dirty || problem !== ''} loading={doc.saving} onClick={() => { void doc.save(renumber(nav)) }}>Save</Button>
        </Group>
      </Group>
      <SaveDialogs stale={doc.stale} error={doc.error} onReload={() => { void doc.reload() }} onCancel={doc.dismissStale} onDismissError={doc.dismissError} />
      {problem && <Alert color="yellow" p="xs" mb="xs">{problem}</Alert>}
      {nav.length === 0 && <Text size="sm" c="dimmed">No navigation entries.</Text>}
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
        <SortableContext items={nav.map((n) => n.static_id)} strategy={verticalListSortingStrategy}>
          <Stack gap="xs">
            {nav.map((n, i) => (
              <Row key={n.static_id} entry={n} nav={nav} pages={pages} authKeys={auth_keys} index={i}
                onChange={(p) => change(i, p)} onRemove={() => remove(i)} onMove={(to) => move(i, to)} />
            ))}
          </Stack>
        </SortableContext>
      </DndContext>
    </Paper>
  )
}
