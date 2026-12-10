import { useEffect, useMemo, useState } from 'react'
import { Alert, Button, Checkbox, Group, Menu, Pagination, Paper, Select, Table, Text, TextInput, Title, UnstyledButton } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { createColumnHelper, flexRender, getCoreRowModel, useReactTable } from '@tanstack/react-table'
import { deleteView, getRegionData, getViews, putView } from '../api/client'
import type { ColumnInfo, Filter, SortSpec, ViewConfig } from '../api/types'
import { usePage } from '../render/PageView'
import type { RegionProps } from '../render/registry'
import { CellRenderer } from './CellRenderer'
import { downloadCsv, toCsv } from './gridCsv'
import { pageSizeOf, useRegionData } from './useRegionData'

type Row = Record<string, unknown>
interface FilterInput { text?: string; from?: string; to?: string }

const kindOf = (c: ColumnInfo): 'number' | 'date' | 'text' => {
  const f = c.format ?? ''
  if (f === 'number' || f === 'money' || f.startsWith('number:')) return 'number'
  if (f === 'date' || f === 'datetime') return 'date'
  return 'text'
}

function toFilters(inputs: Record<string, FilterInput>): Filter[] {
  const out: Filter[] = []
  for (const [column, f] of Object.entries(inputs)) {
    if (f.text) out.push({ column, op: 'contains', value: f.text })
    if (f.from) out.push({ column, op: 'gte', value: f.from })
    if (f.to) out.push({ column, op: 'lte', value: f.to })
  }
  return out
}

function toInputs(filters: Filter[]): Record<string, FilterInput> {
  const out: Record<string, FilterInput> = {}
  for (const f of filters) {
    const cur = (out[f.column] ??= {})
    if (f.op === 'gte') cur.from = f.value ?? ''
    else if (f.op === 'lte') cur.to = f.value ?? ''
    else cur.text = f.value ?? ''
  }
  return out
}

/** Server-sorted/filtered table. settings: {page_size, export}. */
export function GridRegion({ region, children }: RegionProps) {
  const { ws, app, pageNo, values } = usePage()
  const qc = useQueryClient()
  const size = pageSizeOf(region)
  const [pageIdx, setPageIdx] = useState(1)
  const [sort, setSort] = useState<SortSpec[]>([])
  const [inputs, setInputs] = useState<Record<string, FilterInput>>({})
  const [hiddenCols, setHiddenCols] = useState<string[]>([])
  const [debounced] = useDebouncedValue(inputs, 250)
  const filters = useMemo(() => toFilters(debounced), [debounced])
  const [err, setErr] = useState('')

  useEffect(() => setPageIdx(1), [sort, filters])

  const { data, error } = useRegionData(region, { offset: (pageIdx - 1) * size, limit: size, sort, filters })
  const cols = useMemo(() => data?.columns.filter((c) => !c.hidden) ?? [], [data])
  const shown = useMemo(() => cols.filter((c) => !hiddenCols.includes(c.name)), [cols, hiddenCols])

  const tableColumns = useMemo(() => {
    const h = createColumnHelper<Row>()
    return shown.map((c) => h.display({
      id: c.name,
      header: c.heading,
      cell: (ctx) => <CellRenderer col={c} row={ctx.row.original} region={region.static_id} />,
    }))
  }, [shown])
  const table = useReactTable<Row>({
    data: data?.rows ?? [],
    columns: tableColumns,
    getCoreRowModel: getCoreRowModel(),
    manualSorting: true,
    manualFiltering: true,
    manualPagination: true,
  })

  const cycleSort = (name: string) => setSort((s) => {
    const cur = s.find((x) => x.column === name)
    if (!cur) return [{ column: name, desc: false }]
    return cur.desc ? [] : [{ column: name, desc: true }]
  })
  const setInput = (name: string, patch: FilterInput) => setInputs((p) => ({ ...p, [name]: { ...p[name], ...patch } }))

  // Saved views
  const viewsKey = ['views', ws, app, String(pageNo), region.static_id]
  const views = useQuery({ queryKey: viewsKey, queryFn: () => getViews(ws, app, pageNo, region.static_id), retry: false })
  const [viewName, setViewName] = useState('')
  const [selected, setSelected] = useState<string | null>(null)
  const applyView = (name: string | null) => {
    setSelected(name)
    const v = views.data?.find((x) => x.name === name)
    if (!v) return
    setViewName(v.name)
    setSort(v.config.sort ?? [])
    setInputs(toInputs(v.config.filters ?? []))
    setHiddenCols(v.config.hidden_columns ?? [])
  }
  const saveView = async () => {
    const name = viewName.trim()
    if (!name) return
    const config: ViewConfig = { sort, filters: toFilters(inputs), hidden_columns: hiddenCols }
    try {
      await putView(ws, app, pageNo, region.static_id, name, config)
      setSelected(name)
      await qc.invalidateQueries({ queryKey: viewsKey })
      setErr('')
    } catch (e) { setErr(e instanceof Error ? e.message : String(e)) }
  }
  const removeView = async () => {
    if (!selected) return
    try {
      await deleteView(ws, app, pageNo, region.static_id, selected)
      setSelected(null)
      await qc.invalidateQueries({ queryKey: viewsKey })
      setErr('')
    } catch (e) { setErr(e instanceof Error ? e.message : String(e)) }
  }

  // CSV of the current filter, all pages (1000 rows per request).
  const [exporting, setExporting] = useState(false)
  const exportCsv = async () => {
    setExporting(true)
    try {
      const rows: Row[] = []
      let columns = shown
      for (let offset = 0; ; offset += 1000) {
        const d = await getRegionData(ws, app, pageNo, region.static_id, { items: values, offset, limit: 1000, sort, filters })
        columns = d.columns.filter((c) => !c.hidden && !hiddenCols.includes(c.name))
        rows.push(...d.rows)
        if (d.rows.length === 0 || rows.length >= d.total) break
      }
      downloadCsv(`${region.static_id}.csv`, toCsv(columns.map((c) => c.heading), rows.map((r) => columns.map((c) => r[c.name]))))
      setErr('')
    } catch (e) { setErr(e instanceof Error ? e.message : String(e)) } finally { setExporting(false) }
  }

  const pages = data ? Math.max(1, Math.ceil(data.total / size)) : 1
  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      <Group mb="sm" gap="xs" align="flex-end" wrap="wrap">
        <Select aria-label="Saved views" placeholder="Saved views" size="xs" w={160} clearable
          data={(views.data ?? []).map((v) => v.name)} value={selected} onChange={applyView} />
        <TextInput aria-label="View name" placeholder="View name" size="xs" w={140} value={viewName}
          onChange={(e) => setViewName(e.currentTarget.value)} maxLength={100} />
        <Button size="xs" variant="light" onClick={saveView} disabled={!viewName.trim()}>Save view</Button>
        {selected && <Button size="xs" variant="subtle" color="red" onClick={removeView}>Delete view</Button>}
        <Menu closeOnItemClick={false}>
          <Menu.Target><Button size="xs" variant="default">Columns</Button></Menu.Target>
          <Menu.Dropdown>
            {cols.map((c) => (
              <Menu.Item key={c.name} component="div">
                <Checkbox label={c.heading} checked={!hiddenCols.includes(c.name)}
                  onChange={(e) => setHiddenCols((h) => e.currentTarget.checked ? h.filter((n) => n !== c.name) : [...h, c.name])} />
              </Menu.Item>
            ))}
          </Menu.Dropdown>
        </Menu>
        {region.settings.export !== false && (
          <Button size="xs" variant="default" onClick={exportCsv} loading={exporting}>Export CSV</Button>
        )}
      </Group>
      {(error || err) && <Alert color="red" mb="sm">{err || error?.message}</Alert>}
      <Table.ScrollContainer minWidth={300}>
        <Table striped highlightOnHover>
          <Table.Thead>
            {table.getHeaderGroups().map((hg) => (
              <Table.Tr key={hg.id}>
                {hg.headers.map((h) => {
                  const s = sort.find((x) => x.column === h.column.id)
                  return (
                    <Table.Th key={h.id}>
                      <UnstyledButton onClick={() => cycleSort(h.column.id)} fz="sm" fw={600}>
                        {flexRender(h.column.columnDef.header, h.getContext())}{s ? (s.desc ? ' ▼' : ' ▲') : ''}
                      </UnstyledButton>
                    </Table.Th>
                  )
                })}
              </Table.Tr>
            ))}
            <Table.Tr>
              {shown.map((c) => {
                const k = kindOf(c)
                const f = inputs[c.name] ?? {}
                return (
                  <Table.Th key={c.name}>
                    {k === 'text'
                      ? <TextInput size="xs" aria-label={`Filter ${c.heading}`} value={f.text ?? ''} onChange={(e) => setInput(c.name, { text: e.currentTarget.value })} />
                      : (
                        <Group gap={4} wrap="nowrap">
                          <TextInput size="xs" w={k === 'date' ? 130 : 80} type={k === 'date' ? 'date' : 'number'} aria-label={`Filter ${c.heading} from`}
                            value={f.from ?? ''} onChange={(e) => setInput(c.name, { from: e.currentTarget.value })} />
                          <TextInput size="xs" w={k === 'date' ? 130 : 80} type={k === 'date' ? 'date' : 'number'} aria-label={`Filter ${c.heading} to`}
                            value={f.to ?? ''} onChange={(e) => setInput(c.name, { to: e.currentTarget.value })} />
                        </Group>
                      )}
                  </Table.Th>
                )
              })}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {table.getRowModel().rows.map((r) => (
              <Table.Tr key={r.id}>
                {r.getVisibleCells().map((c) => <Table.Td key={c.id}>{flexRender(c.column.columnDef.cell, c.getContext())}</Table.Td>)}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {data && data.rows.length === 0 && <Text c="dimmed" size="sm" mt="xs">No data found</Text>}
      {data && (
        <Group justify="space-between" mt="sm">
          <Text size="sm" c="dimmed">{data.total} rows</Text>
          {pages > 1 && <Pagination value={pageIdx} onChange={setPageIdx} total={pages} size="sm" />}
        </Group>
      )}
      {children}
    </Paper>
  )
}
