import { describe, expect, it } from 'vitest'
import type { Page } from '../types'
import { designerReducer, initialDesigner, type DesignerState } from './designer'

function basePage(): Page {
  return {
    no: 3,
    regions: [
      { static_id: 'r1', seq: 10, type: 'static' },
      { static_id: 'r2', seq: 20, type: 'static' },
      { static_id: 'r1c', seq: 10, type: 'static', parent_static_id: 'r1' },
    ],
    items: [
      { name: 'P3_A', seq: 10, type: 'text', region_static_id: 'r1' },
      { name: 'P3_B', seq: 20, type: 'text', region_static_id: 'r1' },
      { name: 'P3_C', seq: 10, type: 'text', region_static_id: 'r2' },
      { name: 'P3_D', seq: 10, type: 'text', region_static_id: 'r1c' },
    ],
    buttons: [
      { static_id: 'b1', seq: 10, region_static_id: 'r1' },
      { static_id: 'b2', seq: 10, region_static_id: 'r1c' },
    ],
    validations: [{ static_id: 'v1', seq: 10, item_name: 'P3_A', type: 'required' }],
    computations: [{ static_id: 'c1', seq: 10, item_name: 'P3_A', point: 'load', type: 'static' }],
    dynamic_actions: [
      { static_id: 'd1', seq: 10, event: 'change', selector: { type: 'item', name: 'P3_A' } },
      { static_id: 'd2', seq: 20, event: 'click', selector: { type: 'button', name: 'P3_A' } },
      { static_id: 'd3', seq: 30, event: 'load', selector: { type: 'region', name: 'r1' } },
    ],
  }
}
const fresh = (): DesignerState => initialDesigner(basePage(), 'h0')

describe('designerReducer', () => {
  it('initialDesigner starts clean', () => {
    const s = fresh()
    expect(s).toMatchObject({ hash: 'h0', selected: null, past: [], future: [], dirty: false })
  })

  it('loaded clears history and dirty', () => {
    let s = designerReducer(fresh(), { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'x' } })
    s = designerReducer(s, { type: 'loaded', page: { no: 9 }, hash: 'h9' })
    expect(s).toMatchObject({ page: { no: 9 }, hash: 'h9', selected: null, past: [], future: [], dirty: false })
  })

  it('saved keeps history, clears dirty, sets hash', () => {
    let s = designerReducer(fresh(), { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'x' } })
    s = designerReducer(s, { type: 'saved', hash: 'h1', page: s.page })
    expect(s.hash).toBe('h1')
    expect(s.dirty).toBe(false)
    expect(s.past).toHaveLength(1)
  })

  it('saved stays dirty when the page was edited after the saved snapshot', () => {
    const edited = designerReducer(fresh(), { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'x' } })
    const later = designerReducer(edited, { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'xy' } })
    const s = designerReducer(later, { type: 'saved', hash: 'h1', page: edited.page })
    expect(s.hash).toBe('h1')
    expect(s.dirty).toBe(true)
  })

  it('select sets selection without history', () => {
    const s = designerReducer(fresh(), { type: 'select', sel: { kind: 'item', id: 'P3_A' } })
    expect(s.selected).toEqual({ kind: 'item', id: 'P3_A' })
    expect(s.past).toHaveLength(0)
    expect(s.dirty).toBe(false)
  })

  describe('add', () => {
    it('adds an item with generated name, region, defaults, and selects it', () => {
      const s = designerReducer(fresh(), { type: 'add', kind: 'item', componentType: 'text', regionId: 'r2' })
      const it = s.page.items!.find((i) => i.name === 'P3_ITEM1')!
      expect(it).toMatchObject({ type: 'text', region_static_id: 'r2', seq: 20 })
      expect(s.selected).toEqual({ kind: 'item', id: 'P3_ITEM1' })
      expect(s.dirty).toBe(true)
      expect(s.past).toHaveLength(1)
    })

    it('uses the smallest unused n', () => {
      let s = designerReducer(fresh(), { type: 'add', kind: 'region', componentType: 'static' })
      s = designerReducer(s, { type: 'add', kind: 'region', componentType: 'static' })
      s = designerReducer(s, { type: 'remove', sel: { kind: 'region', id: 'region1' } })
      s = designerReducer(s, { type: 'add', kind: 'region', componentType: 'static' })
      expect(s.page.regions!.map((r) => r.static_id)).toEqual(['r1', 'r2', 'r1c', 'region2', 'region1'])
    })

    it('region with regionId becomes a child; type from componentType', () => {
      const s = designerReducer(fresh(), { type: 'add', kind: 'region', componentType: 'report', regionId: 'r2' })
      expect(s.page.regions!.find((r) => r.static_id === 'region1')).toMatchObject({
        type: 'report',
        parent_static_id: 'r2',
        seq: 10,
      })
    })

    it('button uses componentType as action and BUTTON<n> id', () => {
      const s = designerReducer(fresh(), { type: 'add', kind: 'button', componentType: 'submit', regionId: 'r1' })
      expect(s.page.buttons!.find((b) => b.static_id === 'BUTTON1')).toMatchObject({
        action: 'submit',
        region_static_id: 'r1',
        seq: 20,
      })
    })

    it('process, validation, computation defaults', () => {
      let s = designerReducer(fresh(), { type: 'add', kind: 'process', componentType: 'dml' })
      expect(s.page.processes).toEqual([{ static_id: 'process1', seq: 10, type: 'dml', point: 'submit' }])
      s = designerReducer(s, { type: 'add', kind: 'validation', componentType: 'required' })
      expect(s.page.validations!.at(-1)).toMatchObject({ static_id: 'validation1', type: 'required', seq: 20 })
      s = designerReducer(s, { type: 'add', kind: 'computation', componentType: 'sql' })
      expect(s.page.computations!.at(-1)).toMatchObject({
        static_id: 'computation1',
        type: 'sql',
        point: 'submit',
        item_name: '',
      })
    })

    it('dynamic action defaults by event', () => {
      let s = designerReducer(fresh(), { type: 'add', kind: 'da', componentType: 'load' })
      expect(s.page.dynamic_actions!.at(-1)).toMatchObject({
        static_id: 'da1',
        event: 'load',
        selector: { type: 'page' },
        actions: [],
      })
      s = designerReducer(s, { type: 'add', kind: 'da', componentType: 'dialog_closed' })
      expect(s.page.dynamic_actions!.at(-1)!.selector).toEqual({ type: 'page' })
      s = designerReducer(s, { type: 'add', kind: 'da', componentType: 'change' })
      expect(s.page.dynamic_actions!.at(-1)!.selector).toEqual({ type: 'item' })
    })

    it('index positions among siblings and renumbers seq', () => {
      const s = designerReducer(fresh(), { type: 'add', kind: 'item', componentType: 'text', regionId: 'r1', index: 1 })
      const inR1 = s.page.items!.filter((i) => i.region_static_id === 'r1').sort((a, b) => a.seq! - b.seq!)
      expect(inR1.map((i) => [i.name, i.seq])).toEqual([
        ['P3_A', 10],
        ['P3_ITEM1', 20],
        ['P3_B', 30],
      ])
    })
  })

  describe('slot positions', () => {
    const inGroup = (s: DesignerState, region: string, position: string) =>
      s.page.buttons!.filter((b) => b.region_static_id === region && (b.position ?? '') === position)
        .sort((a, b) => a.seq! - b.seq!).map((b) => [b.static_id, b.seq])

    it('add puts a button in the slot and orders it among that slot only', () => {
      let s = designerReducer(fresh(), { type: 'add', kind: 'button', componentType: 'redirect', regionId: 'r1', position: 'top_right' })
      expect(s.page.buttons!.find((b) => b.static_id === 'BUTTON1')).toMatchObject({ region_static_id: 'r1', position: 'top_right', seq: 10 })
      s = designerReducer(s, { type: 'add', kind: 'button', componentType: 'submit', regionId: 'r1', position: 'top_right', index: 0 })
      expect(inGroup(s, 'r1', 'top_right')).toEqual([['BUTTON2', 10], ['BUTTON1', 20]])
      expect(inGroup(s, 'r1', '')).toEqual([['b1', 10]]) // body untouched
    })

    it('add without a position leaves the key off', () => {
      const s = designerReducer(fresh(), { type: 'add', kind: 'item', componentType: 'text', regionId: 'r1', position: '' })
      expect(s.page.items!.at(-1)).not.toHaveProperty('position')
    })

    it('move into a slot sets the position; back to the body removes it', () => {
      let s = designerReducer(fresh(), { type: 'move', kind: 'button', id: 'b1', regionId: 'r1', index: 0, position: 'bottom_left' })
      expect(s.page.buttons!.find((b) => b.static_id === 'b1')!.position).toBe('bottom_left')
      s = designerReducer(s, { type: 'move', kind: 'item', id: 'P3_C', regionId: 'r1', index: 0, position: 'top_left' })
      expect(s.page.items!.find((i) => i.name === 'P3_C')).toMatchObject({ region_static_id: 'r1', position: 'top_left', seq: 10 })
      s = designerReducer(s, { type: 'move', kind: 'button', id: 'b1', regionId: 'r1', index: 9999, position: '' })
      expect(s.page.buttons!.find((b) => b.static_id === 'b1')).not.toHaveProperty('position')
    })
  })

  describe('move', () => {
    it('moves an item across regions and renumbers seq of the target', () => {
      const s = designerReducer(fresh(), { type: 'move', kind: 'item', id: 'P3_A', regionId: 'r2', index: 0 })
      const inR2 = s.page.items!.filter((i) => i.region_static_id === 'r2').sort((a, b) => a.seq! - b.seq!)
      expect(inR2.map((i) => [i.name, i.seq])).toEqual([
        ['P3_A', 10],
        ['P3_C', 20],
      ])
      expect(s.dirty).toBe(true)
      expect(s.past).toHaveLength(1)
    })

    it('reorders within the same region', () => {
      const s = designerReducer(fresh(), { type: 'move', kind: 'item', id: 'P3_A', regionId: 'r1', index: 1 })
      const inR1 = s.page.items!.filter((i) => i.region_static_id === 'r1').sort((a, b) => a.seq! - b.seq!)
      expect(inR1.map((i) => [i.name, i.seq])).toEqual([
        ['P3_B', 10],
        ['P3_A', 20],
      ])
    })

    it('moves a region to top level and under another parent', () => {
      let s = designerReducer(fresh(), { type: 'move', kind: 'region', id: 'r1c', regionId: '', index: 2 })
      expect(s.page.regions!.find((r) => r.static_id === 'r1c')).toMatchObject({ parent_static_id: '', seq: 30 })
      s = designerReducer(s, { type: 'move', kind: 'region', id: 'r2', regionId: 'r1', index: 0 })
      expect(s.page.regions!.find((r) => r.static_id === 'r2')!.parent_static_id).toBe('r1')
    })

    it('moves a button', () => {
      const s = designerReducer(fresh(), { type: 'move', kind: 'button', id: 'b1', regionId: 'r2', index: 0 })
      expect(s.page.buttons!.find((b) => b.static_id === 'b1')).toMatchObject({ region_static_id: 'r2', seq: 10 })
    })

    it('refuses to move a region into itself or a descendant', () => {
      const s = fresh()
      expect(designerReducer(s, { type: 'move', kind: 'region', id: 'r1', regionId: 'r1c', index: 0 })).toBe(s)
    })
  })

  describe('remove', () => {
    it('cascades to child regions and their items/buttons, clears selection', () => {
      let s = designerReducer(fresh(), { type: 'select', sel: { kind: 'item', id: 'P3_D' } })
      s = designerReducer(s, { type: 'remove', sel: { kind: 'region', id: 'r1' } })
      expect(s.page.regions!.map((r) => r.static_id)).toEqual(['r2'])
      expect(s.page.items!.map((i) => i.name)).toEqual(['P3_C'])
      expect(s.page.buttons).toEqual([])
      expect(s.selected).toBeNull()
      expect(s.dirty).toBe(true)
    })

    it('removing an item keeps unrelated selection', () => {
      let s = designerReducer(fresh(), { type: 'select', sel: { kind: 'item', id: 'P3_C' } })
      s = designerReducer(s, { type: 'remove', sel: { kind: 'item', id: 'P3_A' } })
      expect(s.selected).toEqual({ kind: 'item', id: 'P3_C' })
      expect(s.page.items!.map((i) => i.name)).toEqual(['P3_B', 'P3_C', 'P3_D'])
    })

    it('removing the selected component clears selection', () => {
      let s = designerReducer(fresh(), { type: 'select', sel: { kind: 'validation', id: 'v1' } })
      s = designerReducer(s, { type: 'remove', sel: { kind: 'validation', id: 'v1' } })
      expect(s.selected).toBeNull()
      expect(s.page.validations).toEqual([])
    })
  })

  describe('update', () => {
    it('replaces keys and merges settings shallowly', () => {
      let s = designerReducer(fresh(), { type: 'update', sel: { kind: 'region', id: 'r1' }, patch: { settings: { a: 1 }, title: 'T' } })
      s = designerReducer(s, { type: 'update', sel: { kind: 'region', id: 'r1' }, patch: { settings: { b: 2 } } })
      expect(s.page.regions![0]).toMatchObject({ title: 'T', settings: { a: 1, b: 2 } })
    })

    it('updates the page itself with sel id ""', () => {
      const s = designerReducer(fresh(), { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'Hello' } })
      expect(s.page.title).toBe('Hello')
    })

    it('item rename cascades and keeps selection on the renamed item', () => {
      let s = designerReducer(fresh(), { type: 'select', sel: { kind: 'item', id: 'P3_A' } })
      s = designerReducer(s, { type: 'update', sel: { kind: 'item', id: 'P3_A' }, patch: { name: 'P3_Z' } })
      expect(s.page.items![0].name).toBe('P3_Z')
      expect(s.page.validations![0].item_name).toBe('P3_Z')
      expect(s.page.computations![0].item_name).toBe('P3_Z')
      expect(s.page.dynamic_actions![0].selector.name).toBe('P3_Z')
      // button selector with same name text is untouched
      expect(s.page.dynamic_actions![1].selector.name).toBe('P3_A')
      expect(s.selected).toEqual({ kind: 'item', id: 'P3_Z' })
    })

    it('region rename cascades', () => {
      const s = designerReducer(fresh(), { type: 'update', sel: { kind: 'region', id: 'r1' }, patch: { static_id: 'main' } })
      expect(s.page.regions!.find((r) => r.static_id === 'r1c')!.parent_static_id).toBe('main')
      expect(s.page.items!.filter((i) => i.region_static_id === 'main').map((i) => i.name)).toEqual(['P3_A', 'P3_B'])
      expect(s.page.buttons![0].region_static_id).toBe('main')
      expect(s.page.dynamic_actions![2].selector.name).toBe('main')
    })

    it('button rename rewrites button selectors only', () => {
      const s = designerReducer(fresh(), { type: 'update', sel: { kind: 'button', id: 'b1' }, patch: { static_id: 'save' } })
      expect(s.page.buttons![0].static_id).toBe('save')
      expect(s.page.dynamic_actions![1].selector.name).toBe('P3_A')
    })

    it('missing component is a no-op returning the same state', () => {
      const s = fresh()
      expect(designerReducer(s, { type: 'update', sel: { kind: 'item', id: 'nope' }, patch: { label: 'x' } })).toBe(s)
      expect(designerReducer(s, { type: 'remove', sel: { kind: 'item', id: 'nope' } })).toBe(s)
      expect(designerReducer(s, { type: 'move', kind: 'item', id: 'nope', regionId: 'r1', index: 0 })).toBe(s)
    })
  })

  describe('history', () => {
    it('undo/redo restore pages and keep dirty', () => {
      const s0 = fresh()
      const s1 = designerReducer(s0, { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'A' } })
      const s2 = designerReducer(s1, { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'B' } })
      const u = designerReducer(s2, { type: 'undo' })
      expect(u.page.title).toBe('A')
      expect(u.future).toHaveLength(1)
      expect(u.dirty).toBe(true)
      const u2 = designerReducer(u, { type: 'undo' })
      expect(u2.page).toBe(s0.page)
      const r = designerReducer(u2, { type: 'redo' })
      expect(r.page.title).toBe('A')
      expect(designerReducer(r, { type: 'redo' }).page.title).toBe('B')
    })

    it('a new edit clears future', () => {
      let s = designerReducer(fresh(), { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'A' } })
      s = designerReducer(s, { type: 'undo' })
      s = designerReducer(s, { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: 'C' } })
      expect(s.future).toEqual([])
    })

    it('empty undo/redo return the same state', () => {
      const s = fresh()
      expect(designerReducer(s, { type: 'undo' })).toBe(s)
      expect(designerReducer(s, { type: 'redo' })).toBe(s)
    })

    it('caps past at 100', () => {
      let s = fresh()
      for (let i = 0; i < 105; i++) {
        s = designerReducer(s, { type: 'update', sel: { kind: 'page', id: '' }, patch: { title: String(i) } })
      }
      expect(s.past).toHaveLength(100)
    })
  })

  it('is pure: edits never mutate the previous page', () => {
    const s = fresh()
    const before = structuredClone(s.page)
    const page = s.page
    let n = designerReducer(s, { type: 'add', kind: 'item', componentType: 'text', regionId: 'r1', index: 0 })
    n = designerReducer(n, { type: 'move', kind: 'item', id: 'P3_A', regionId: 'r2', index: 0 })
    n = designerReducer(n, { type: 'update', sel: { kind: 'item', id: 'P3_B' }, patch: { name: 'P3_Q', settings: { x: 1 } } })
    n = designerReducer(n, { type: 'remove', sel: { kind: 'region', id: 'r1' } })
    expect(s.page).toBe(page)
    expect(page).toEqual(before)
    expect(s.past).toEqual([])
  })
})

describe('reorder (processes, validations, computations, dynamic actions)', () => {
  const page = (): Page => ({
    no: 3,
    processes: [
      { static_id: 'fetch', seq: 10, point: 'load', type: 'form_fetch' },
      { static_id: 'dml', seq: 10, point: 'submit', type: 'form_dml' },
      { static_id: 'close', seq: 20, point: 'submit', type: 'close_dialog' },
      { static_id: 'late', seq: 30, point: 'submit', type: 'sql' },
    ],
    validations: [
      { static_id: 'v1', seq: 5, type: 'required' },
      { static_id: 'v2', seq: 7, type: 'required' },
    ],
    computations: [
      { static_id: 'c1', seq: 10, item_name: 'X', point: 'load', type: 'static' },
      { static_id: 'c2', seq: 20, item_name: 'X', point: 'submit', type: 'static' },
    ],
    dynamic_actions: [
      { static_id: 'd1', seq: 10, event: 'load', selector: { type: 'page' } },
      { static_id: 'd2', seq: 20, event: 'load', selector: { type: 'page' } },
    ],
  })
  const seqs = (l: { static_id: string; seq?: number }[] | undefined) => Object.fromEntries((l ?? []).map((x) => [x.static_id, x.seq]))

  it('moves a process up among the processes of its point and renumbers them 10, 20, ...', () => {
    const s = designerReducer(initialDesigner(page(), 'h'), { type: 'reorder', kind: 'process', id: 'late', delta: -1 })
    expect(seqs(s.page.processes)).toEqual({ fetch: 10, dml: 10, late: 20, close: 30 })
    expect(s.dirty).toBe(true)
    expect(s.past).toHaveLength(1)
  })

  it('does not move past the first or last of its group (other points do not count)', () => {
    const s0 = initialDesigner(page(), 'h')
    expect(designerReducer(s0, { type: 'reorder', kind: 'process', id: 'dml', delta: -1 })).toBe(s0)
    expect(designerReducer(s0, { type: 'reorder', kind: 'process', id: 'fetch', delta: 1 })).toBe(s0)
    expect(designerReducer(s0, { type: 'reorder', kind: 'computation', id: 'c1', delta: 1 })).toBe(s0)
    expect(designerReducer(s0, { type: 'reorder', kind: 'process', id: 'nope', delta: 1 })).toBe(s0)
  })

  it('reorders validations and dynamic actions', () => {
    let s = designerReducer(initialDesigner(page(), 'h'), { type: 'reorder', kind: 'validation', id: 'v1', delta: 1 })
    expect(seqs(s.page.validations)).toEqual({ v2: 10, v1: 20 })
    s = designerReducer(s, { type: 'reorder', kind: 'da', id: 'd2', delta: -1 })
    expect(seqs(s.page.dynamic_actions)).toEqual({ d2: 10, d1: 20 })
  })

  it('a process added from the palette can be moved before close_dialog', () => {
    let s = designerReducer(initialDesigner(page(), 'h'), { type: 'add', kind: 'process', componentType: 'sql' })
    const id = s.selected!.id
    const order = () => [...(s.page.processes ?? [])].filter((p) => p.point === 'submit').sort((a, b) => a.seq! - b.seq!).map((p) => p.static_id)
    expect(order().at(-1)).toBe(id)
    s = designerReducer(s, { type: 'reorder', kind: 'process', id, delta: -1 })
    s = designerReducer(s, { type: 'reorder', kind: 'process', id, delta: -1 })
    expect(order()).toEqual(['dml', id, 'close', 'late'])
  })
})
