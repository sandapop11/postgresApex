import type { Dispatch } from 'react'
import { Box, Text, UnstyledButton } from '@mantine/core'
import type { DesignerAction, Kind, Sel } from '../state/designer'
import type { Page } from '../types'

const bySeq = <T extends { seq?: number }>(a: T, b: T) => (a.seq ?? 0) - (b.seq ?? 0)

function Row({ kind, id, label, depth, selected, dispatch }: {
  kind: Kind; id: string; label: string; depth: number; selected: Sel | null; dispatch: Dispatch<DesignerAction>
}) {
  const on = selected?.kind === kind && selected.id === id
  return (
    <UnstyledButton
      data-testid={`tree-${kind}-${id}`} data-selected={on}
      onClick={() => dispatch({ type: 'select', sel: { kind, id } })}
      style={{ paddingLeft: 8 + depth * 14, background: on ? 'var(--mantine-color-blue-1)' : undefined, display: 'block', width: '100%' }}
    >
      <Text size="sm" span fw={on ? 700 : 400}>{label}</Text>
    </UnstyledButton>
  )
}

/** Every component of the page by hierarchy: regions with their items and buttons, page-level buttons, then processes, validations, computations, DAs. */
export function Tree({ page, selected, dispatch }: { page: Page; selected: Sel | null; dispatch: Dispatch<DesignerAction> }) {
  const row = (kind: Kind, id: string, label: string, depth: number) => (
    <Row key={`${kind}:${id}`} kind={kind} id={id} label={label} depth={depth} selected={selected} dispatch={dispatch} />
  )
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
      {group('Processes', [...(page.processes ?? [])].sort(bySeq).map((x) => row('process', x.static_id, `${x.static_id} (${x.type})`, 1)))}
      {group('Validations', [...(page.validations ?? [])].sort(bySeq).map((x) => row('validation', x.static_id, `${x.static_id} (${x.type})`, 1)))}
      {group('Computations', [...(page.computations ?? [])].sort(bySeq).map((x) => row('computation', x.static_id, `${x.item_name} (${x.type})`, 1)))}
      {group('Dynamic actions', [...(page.dynamic_actions ?? [])].sort(bySeq).map((x) => row('da', x.static_id, `${x.static_id} (${x.event})`, 1)))}
    </Box>
  )
}
