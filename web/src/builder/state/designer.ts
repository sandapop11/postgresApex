import type { Page } from '../types'

export type Kind = 'page' | 'region' | 'item' | 'button' | 'process' | 'validation' | 'computation' | 'da'
export interface Sel {
  kind: Kind
  id: string // static_id, item name; '' for the page
}
export interface DesignerState {
  page: Page
  hash: string
  selected: Sel | null
  past: Page[]
  future: Page[]
  dirty: boolean
}
export type DesignerAction =
  | { type: 'loaded'; page: Page; hash: string }
  | { type: 'saved'; hash: string; page: Page }
  | { type: 'select'; sel: Sel | null }
  /** position: the region slot a new item/button goes to (unset or '' = the body). */
  | { type: 'add'; kind: Exclude<Kind, 'page'>; componentType: string; regionId?: string; index?: number; position?: string }
  /** position: the region slot a moved item/button lands in ('' = the body); ignored for regions. */
  | { type: 'move'; kind: 'region' | 'item' | 'button'; id: string; regionId: string; index: number; position?: string }
  | { type: 'reorder'; kind: OrderedKind; id: string; delta: -1 | 1 }
  | { type: 'update'; sel: Sel; patch: Record<string, unknown> }
  | { type: 'remove'; sel: Sel }
  | { type: 'undo' }
  | { type: 'redo' }

const HISTORY_CAP = 100

/** Kinds without a place on the canvas whose order (seq) is their execution order. */
export type OrderedKind = 'process' | 'validation' | 'computation' | 'da'
/** The run group a component's seq orders it in: processes and computations run per point. */
export const orderGroup = (k: OrderedKind, c: object): string =>
  k === 'process' || k === 'computation' ? String((c as { point?: unknown }).point ?? '') : ''

type CollKey = 'regions' | 'items' | 'buttons' | 'processes' | 'validations' | 'computations' | 'dynamic_actions'
type Comp = { seq?: number } & Record<string, unknown>
type ComponentKind = Exclude<Kind, 'page'>

const COLL: Record<ComponentKind, CollKey> = {
  region: 'regions',
  item: 'items',
  button: 'buttons',
  process: 'processes',
  validation: 'validations',
  computation: 'computations',
  da: 'dynamic_actions',
}
const idField = (k: ComponentKind) => (k === 'item' ? 'name' : 'static_id')
/** Field that places a component inside a region/parent; undefined for flat kinds. */
const parentField = (k: ComponentKind) =>
  k === 'region' ? 'parent_static_id' : k === 'item' || k === 'button' ? 'region_static_id' : undefined

const list = (p: Page, k: ComponentKind): Comp[] => (p[COLL[k]] ?? []) as unknown as Comp[]
const withList = (p: Page, k: ComponentKind, l: Comp[]): Page => ({ ...p, [COLL[k]]: l })
const getId = (c: Comp, k: ComponentKind) => c[idField(k)] as string
const parentOf = (c: Comp, k: ComponentKind) => {
  const f = parentField(k)
  return f ? ((c[f] as string | undefined) ?? '') : ''
}

/** Renumber seq of the comps in `ordered` to 10,20,… (returns a map from comp to its new copy). */
function renumber(ordered: Comp[]): Map<Comp, Comp> {
  const m = new Map<Comp, Comp>()
  ordered.forEach((c, i) => m.set(c, { ...c, seq: (i + 1) * 10 }))
  return m
}
const bySeq = (a: Comp, b: Comp) => (a.seq ?? 0) - (b.seq ?? 0)

/** Items and buttons are ordered per region slot (position; '' = the body), other kinds per parent. */
const groupOf = (c: Comp, k: ComponentKind) =>
  k === 'item' || k === 'button' ? `${parentOf(c, k)}\u0000${(c.position as string | undefined) ?? ''}` : parentOf(c, k)

/** Siblings of `k` in `group` (see groupOf), ordered by seq, excluding the component with id `exceptId`. */
function siblings(p: Page, k: ComponentKind, group: string, exceptId?: string): Comp[] {
  return list(p, k)
    .filter((c) => getId(c, k) !== exceptId && (!parentField(k) || groupOf(c, k) === group))
    .sort(bySeq)
}

/** Sets or (for '' / undefined) removes an item's or button's position. */
function withPosition(c: Comp, position: string | undefined): Comp {
  const { position: _old, ...rest } = c
  return position ? { ...rest, position } : rest
}

/** Insert `comp` into its siblings at `index` (omitted = append) and renumber the group; `comp` must not be in `p` yet or be replaced by id. */
function place(p: Page, k: ComponentKind, comp: Comp, index?: number): Page {
  const sibs = siblings(p, k, groupOf(comp, k), getId(comp, k))
  const at = index === undefined ? sibs.length : Math.max(0, Math.min(index, sibs.length))
  const ordered = [...sibs.slice(0, at), comp, ...sibs.slice(at)]
  const re = renumber(ordered)
  const existing = list(p, k)
  const id = getId(comp, k)
  const had = existing.some((c) => getId(c, k) === id)
  const next = existing.map((c) => (getId(c, k) === id ? re.get(comp)! : (re.get(c) ?? c)))
  if (!had) next.push(re.get(comp)!)
  return withList(p, k, next)
}

function smallestUnused(taken: Set<string>, make: (n: number) => string): string {
  for (let n = 1; ; n++) if (!taken.has(make(n))) return make(n)
}

function newId(p: Page, k: ComponentKind): string {
  const taken = new Set(list(p, k).map((c) => getId(c, k)))
  const make =
    k === 'item'
      ? (n: number) => `P${p.no}_ITEM${n}`
      : k === 'region'
        ? (n: number) => `region${n}`
        : k === 'button'
          ? (n: number) => `BUTTON${n}`
          : (n: number) => `${k}${n}`
  return smallestUnused(taken, make)
}

function buildComponent(p: Page, a: Extract<DesignerAction, { type: 'add' }>): Comp {
  const id = newId(p, a.kind)
  const region = a.regionId ?? ''
  switch (a.kind) {
    case 'region':
      return { static_id: id, type: a.componentType, ...(a.regionId ? { parent_static_id: a.regionId } : {}) }
    case 'item':
      return withPosition({ name: id, type: a.componentType, region_static_id: region }, a.position)
    case 'button':
      return withPosition({ static_id: id, action: a.componentType, region_static_id: region }, a.position)
    case 'process':
      return { static_id: id, type: a.componentType, point: 'submit' }
    case 'validation':
      return { static_id: id, type: a.componentType }
    case 'computation':
      return { static_id: id, type: a.componentType, point: 'submit', item_name: '' }
    case 'da':
      return {
        static_id: id,
        event: a.componentType,
        selector: { type: a.componentType === 'load' || a.componentType === 'dialog_closed' ? 'page' : 'item' },
        actions: [],
      }
  }
}

/** Ids of region `id` and all its descendant regions. */
function regionTree(p: Page, id: string): Set<string> {
  const out = new Set([id])
  let grew = true
  while (grew) {
    grew = false
    for (const r of p.regions ?? []) {
      if (!out.has(r.static_id) && r.parent_static_id && out.has(r.parent_static_id)) {
        out.add(r.static_id)
        grew = true
      }
    }
  }
  return out
}

function exists(p: Page, sel: Sel): boolean {
  if (sel.kind === 'page') return true
  return list(p, sel.kind).some((c) => getId(c, sel.kind as ComponentKind) === sel.id)
}

const SELECTOR_TYPE: Partial<Record<ComponentKind, string>> = { item: 'item', region: 'region', button: 'button' }

function renameRefs(p: Page, k: 'item' | 'region' | 'button', from: string, to: string): Page {
  let next = p
  if (k === 'item') {
    next = {
      ...next,
      validations: next.validations?.map((v) => (v.item_name === from ? { ...v, item_name: to } : v)),
      computations: next.computations?.map((c) => (c.item_name === from ? { ...c, item_name: to } : c)),
    }
  } else if (k === 'region') {
    next = {
      ...next,
      regions: next.regions?.map((r) => (r.parent_static_id === from ? { ...r, parent_static_id: to } : r)),
      items: next.items?.map((i) => (i.region_static_id === from ? { ...i, region_static_id: to } : i)),
      buttons: next.buttons?.map((b) => (b.region_static_id === from ? { ...b, region_static_id: to } : b)),
    }
  }
  next = {
    ...next,
    dynamic_actions: next.dynamic_actions?.map((d) =>
      d.selector.type === SELECTOR_TYPE[k] && d.selector.name === from ? { ...d, selector: { ...d.selector, name: to } } : d,
    ),
  }
  // drop keys that were absent and stayed undefined
  for (const key of Object.keys(next) as (keyof Page)[]) if (next[key] === undefined) delete next[key]
  return next
}

function applyPatch<T extends Record<string, unknown>>(target: T, patch: Record<string, unknown>): T {
  const out: Record<string, unknown> = { ...target, ...patch }
  if (patch.settings && typeof patch.settings === 'object') {
    out.settings = { ...((target.settings as Record<string, unknown> | undefined) ?? {}), ...(patch.settings as object) }
  }
  return out as T
}

function edit(s: DesignerState, page: Page, selected: Sel | null = s.selected): DesignerState {
  return { ...s, page, selected, past: [...s.past, s.page].slice(-HISTORY_CAP), future: [], dirty: true }
}

export function initialDesigner(page: Page, hash: string): DesignerState {
  return { page, hash, selected: null, past: [], future: [], dirty: false }
}

export function designerReducer(s: DesignerState, a: DesignerAction): DesignerState {
  switch (a.type) {
    case 'loaded':
      return initialDesigner(a.page, a.hash)
    case 'saved':
      // Edits made while the save was in flight leave the page a different object: stay dirty.
      return { ...s, hash: a.hash, dirty: s.page === a.page ? false : s.dirty }
    case 'select':
      return { ...s, selected: a.sel }
    case 'add': {
      const comp = buildComponent(s.page, a)
      const page = place(s.page, a.kind, comp, a.index)
      return edit(s, page, { kind: a.kind, id: getId(comp, a.kind) })
    }
    case 'move': {
      const comp = list(s.page, a.kind).find((c) => getId(c, a.kind) === a.id)
      if (!comp) return s
      if (a.kind === 'region' && regionTree(s.page, a.id).has(a.regionId)) return s
      let moved: Comp = { ...comp, [parentField(a.kind)!]: a.regionId }
      if (a.kind !== 'region') moved = withPosition(moved, a.position)
      return edit(s, place(s.page, a.kind, moved, a.index))
    }
    case 'reorder': {
      // Swap with the neighbour in the component's run group, then renumber that group 10, 20, ...
      const all = list(s.page, a.kind)
      const comp = all.find((c) => getId(c, a.kind) === a.id)
      if (!comp) return s
      const group = all.filter((c) => orderGroup(a.kind, c) === orderGroup(a.kind, comp)).sort(bySeq)
      const i = group.indexOf(comp)
      const j = i + a.delta
      if (j < 0 || j >= group.length) return s
      const swapped = [...group]
      swapped[i] = group[j]
      swapped[j] = group[i]
      const re = renumber(swapped)
      return edit(s, withList(s.page, a.kind, all.map((c) => re.get(c) ?? c)))
    }
    case 'update': {
      const { sel, patch } = a
      if (!exists(s.page, sel)) return s
      if (sel.kind === 'page') return edit(s, applyPatch(s.page as unknown as Record<string, unknown>, patch) as unknown as Page)
      const k = sel.kind
      const field = idField(k)
      const newName = patch[field]
      const renamed = typeof newName === 'string' && newName !== sel.id
      if (renamed && list(s.page, k).some((c) => getId(c, k) === newName)) return s // would collide
      let page = withList(
        s.page,
        k,
        list(s.page, k).map((c) => (getId(c, k) === sel.id ? applyPatch(c, patch) : c)),
      )
      let selected = s.selected
      if (renamed) {
        if (k === 'item' || k === 'region' || k === 'button') page = renameRefs(page, k, sel.id, newName)
        if (selected?.kind === k && selected.id === sel.id) selected = { kind: k, id: newName }
      }
      return edit(s, page, selected)
    }
    case 'remove': {
      const { sel } = a
      if (sel.kind === 'page' || !exists(s.page, sel)) return s
      const k = sel.kind
      let page: Page
      let gone: (x: Sel) => boolean
      if (k === 'region') {
        const tree = regionTree(s.page, sel.id)
        page = {
          ...s.page,
          regions: s.page.regions?.filter((r) => !tree.has(r.static_id)),
          items: s.page.items?.filter((i) => !tree.has(i.region_static_id ?? '')),
          buttons: s.page.buttons?.filter((b) => !tree.has(b.region_static_id ?? '')),
        }
        const items = new Set((s.page.items ?? []).filter((i) => tree.has(i.region_static_id ?? '')).map((i) => i.name))
        const buttons = new Set((s.page.buttons ?? []).filter((b) => tree.has(b.region_static_id ?? '')).map((b) => b.static_id))
        gone = (x) =>
          (x.kind === 'region' && tree.has(x.id)) || (x.kind === 'item' && items.has(x.id)) || (x.kind === 'button' && buttons.has(x.id))
      } else {
        page = withList(s.page, k, list(s.page, k).filter((c) => getId(c, k) !== sel.id))
        gone = (x) => x.kind === k && x.id === sel.id
      }
      return edit(s, page, s.selected && gone(s.selected) ? null : s.selected)
    }
    case 'undo': {
      if (s.past.length === 0) return s
      const page = s.past[s.past.length - 1]
      return {
        ...s,
        page,
        past: s.past.slice(0, -1),
        future: [s.page, ...s.future],
        selected: s.selected && exists(page, s.selected) ? s.selected : null,
        dirty: true,
      }
    }
    case 'redo': {
      if (s.future.length === 0) return s
      const page = s.future[0]
      return {
        ...s,
        page,
        past: [...s.past, s.page].slice(-HISTORY_CAP),
        future: s.future.slice(1),
        selected: s.selected && exists(page, s.selected) ? s.selected : null,
        dirty: true,
      }
    }
  }
}
