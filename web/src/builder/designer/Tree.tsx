import type { Dispatch } from 'react'
import { ActionIcon, Box, Group, Text, UnstyledButton } from '@mantine/core'
import { orderGroup, type DesignerAction, type Kind, type OrderedKind, type Sel } from '../state/designer'
import type { Page } from '../types'

const bySeq = <T extends { seq?: number }>(a: T, b: T) => (a.seq ?? 0) - (b.seq ?? 0)
const POINTS = ['load', 'submit', 'ajax']
/** Processes and computations by point (load, submit, ajax), then seq: the order they run in. */
const byPointSeq = <T extends { seq?: number; point?: string }>(a: T, b: T) =>
  POINTS.indexOf(a.point ?? '') - POINTS.indexOf(b.point ?? '') || bySeq(a, b)

/** Move buttons of a row whose order is its execution order; `first`/`last` within its run group. */
interface Order { kind: OrderedKind; first: boolean; last: boolean }

function Row({ kind, id, label, depth, selected, dispatch, order }: {
  kind: Kind; id: string; label: string; depth: number; selected: Sel | null; dispatch: Dispatch<DesignerAction>; order?: Order
}) {
  const on = selected?.kind === kind && selected.id === id
  const select = (
    <UnstyledButton
      data-testid={`tree-${kind}-${id}`} data-selected={on}
      onClick={() => dispatch({ type: 'select', sel: { kind, id } })}
      style={{ paddingLeft: 8 + depth * 14, background: on ? 'var(--mantine-color-blue-1)' : undefined, display: 'block', width: '100%' }}
    >
      <Text size="sm" span fw={on ? 700 : 400}>{label}</Text>
    </UnstyledButton>
  )
  if (!order) return select
  const move = (delta: -1 | 1) => dispatch({ type: 'reorder', kind: order.kind, id, delta })
  return (
    <Group gap={0} wrap="nowrap">
      <Box style={{ flex: 1, minWidth: 0 }}>{select}</Box>
      <ActionIcon size="xs" variant="subtle" aria-label={`Move ${id} up`} disabled={order.first} onClick={() => move(-1)}>{'\u25B2'}</ActionIcon>
      <ActionIcon size="xs" variant="subtle" aria-label={`Move ${id} down`} disabled={order.last} onClick={() => move(1)}>{'\u25BC'}</ActionIcon>
    </Group>
  )
}

/**
 * Every component of the page by hierarchy: regions with their items and buttons, page-level buttons, then processes,
 * validations, computations, DAs in run order, each with Up/Down buttons (processes and computations move within
 * their point).
 */
export function Tree({ page, selected, dispatch }: { page: Page; selected: Sel | null; dispatch: Dispatch<DesignerAction> }) {
  const row = (kind: Kind, id: string, label: string, depth: number, order?: Order) => (
    <Row key={`${kind}:${id}`} kind={kind} id={id} label={label} depth={depth} selected={selected} dispatch={dispatch} order={order} />
  )
  /** Rows of an ordered kind, sorted as they run, with their place in their run group. */
  const ordered = <T extends { static_id: string; seq?: number; point?: string }>(
    kind: OrderedKind, list: T[] | undefined, label: (x: T) => string,
  ) => {
    const sorted = [...(list ?? [])].sort(kind === 'process' || kind === 'computation' ? byPointSeq : bySeq)
    return sorted.map((x, i) => {
      const g = orderGroup(kind, x)
      const first = i === 0 || orderGroup(kind, sorted[i - 1]) !== g
      const last = i === sorted.length - 1 || orderGroup(kind, sorted[i + 1]) !== g
      return row(kind, x.static_id, label(x), 1, { kind, first, last })
    })
  }
  const regionRows = (parent: string, depth: number): React.ReactNode[] =>
    (page.regions ?? []).filter((r) => (r.parent_static_id ?? '') === parent).sort(bySeq).flatMap((r) => [
      row('region', r.static_id, `${r.title || r.static_id} (${r.type})`, depth),
      ...(page.items ?? []).filter((i) => i.region_static_id === r.static_id).sort(bySeq).map((i) => row('item', i.name, `${i.name} (${i.type})`, depth + 1)),
      ...regionRows(r.static_id, depth + 1),
      ...(page.buttons ?? []).filter((b) => b.region_static_id === r.static_id).sort(bySeq).map((b) => row('button', b.static_id, `${b.label || b.static_id} [button]`, depth + 1)),
    ])
  // Page-level buttons (no region, or one that does not exist) are listed on their own.
  const regionIds = new Set((page.regions ?? []).map((r) => r.static_id))
  const group = (title: string, rows: React.ReactNode[]) =>
    rows.length > 0 && (
      <Box mt="xs">
        <Text size="xs" fw={700} tt="uppercase" px={8}>{title}</Text>
        {rows}
      </Box>
    )
  return (
    <Box data-testid="tree">
      {row('page', '', `Page ${page.no}${page.title ? ` - ${page.title}` : ''}`, 0)}
      {regionRows('', 1)}
      {group('Buttons', [...(page.buttons ?? [])].filter((b) => !regionIds.has(b.region_static_id ?? '')).sort(bySeq)
        .map((b) => row('button', b.static_id, `${b.label || b.static_id} [button]`, 1)))}
      {group('Processes', ordered('process', page.processes, (x) => `${x.static_id} (${x.point}: ${x.type})`))}
      {group('Validations', ordered('validation', page.validations, (x) => `${x.static_id} (${x.type})`))}
      {group('Computations', ordered('computation', page.computations, (x) => `${x.item_name} (${x.point}: ${x.type})`))}
      {group('Dynamic actions', ordered('da', page.dynamic_actions, (x) => `${x.static_id} (${x.event})`))}
    </Box>
  )
}
