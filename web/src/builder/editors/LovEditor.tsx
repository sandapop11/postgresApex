import { useState } from 'react'
import { ActionIcon, Alert, Button, Group, Loader, NativeSelect, Paper, Stack, Table, Text, TextInput, Title } from '@mantine/core'
import { builderApi } from '../api'
import type { RegionProps } from '../../render/registry'
import { SaveDialogs } from '../designer/SaveBar'
import type { BuilderApp, LOV, LOVRow } from '../types'
import { useAppDoc } from './appDoc'
import { SqlEditor } from './SqlEditor'

interface Row { name: string; type: string; static_values: LOVRow[]; sql: string }

const pickLovs = (app: BuilderApp): Row[] =>
  Object.entries(app.lovs ?? {}).map(([name, l]) => ({ name, type: l.type, static_values: l.static_values ?? [], sql: l.sql ?? '' }))

/** The first problem that blocks saving, or ''. */
export function lovProblem(rows: Row[]): string {
  const seen = new Set<string>()
  for (const r of rows) {
    const n = r.name.trim()
    if (n === '') return 'Every LOV needs a name.'
    if (seen.has(n)) return `Duplicate LOV name "${n}".`
    seen.add(n)
    if (r.type === 'static' && r.static_values.some((v) => v.return.trim() === '')) return `LOV "${n}" has a row without a return value.`
  }
  return ''
}

function toMap(rows: Row[]): Record<string, LOV> {
  const out: Record<string, LOV> = {}
  for (const r of rows) {
    out[r.name.trim()] = r.type === 'sql' ? { type: 'sql', sql: r.sql } : { type: 'static', static_values: r.static_values }
  }
  return out
}

/** LOV editor of the builder app: list of LOVs with an edit form (static rows or SQL). */
export default function LovEditor({ region }: RegionProps) {
  const doc = useAppDoc(pickLovs, (rows, hash) => builderApi.saveLovs(toMap(rows), hash), 'LOVs')
  const [sel, setSel] = useState(0)
  const rows = doc.draft
  if (doc.app.isError) return <Alert color="red">{doc.app.error.message}</Alert>
  if (!rows) return <Loader size="sm" />

  const cur = rows[Math.min(sel, rows.length - 1)] as Row | undefined
  const idx = cur ? rows.indexOf(cur) : -1
  const patch = (p: Partial<Row>) => doc.setDraft(rows.map((r, i) => (i === idx ? { ...r, ...p } : r)))
  const problem = lovProblem(rows)
  const add = () => {
    doc.setDraft([...rows, { name: '', type: 'static', static_values: [], sql: '' }])
    setSel(rows.length)
  }
  const remove = () => {
    doc.setDraft(rows.filter((_, i) => i !== idx))
    setSel(0)
  }

  return (
    <Paper withBorder p="md">
      <Group justify="space-between" mb="xs">
        <Title order={4}>{region.title || 'List of values'}</Title>
        <Group gap="xs">
          <Button variant="default" onClick={add}>Add LOV</Button>
          <Button disabled={!doc.dirty || problem !== ''} loading={doc.saving} onClick={() => { void doc.save(rows) }}>Save</Button>
        </Group>
      </Group>
      <SaveDialogs stale={doc.stale} error={doc.error} onReload={() => { void doc.reload() }} onCancel={doc.dismissStale} onDismissError={doc.dismissError} />
      {problem && <Alert color="yellow" p="xs" mb="xs">{problem}</Alert>}
      <Group align="flex-start" wrap="nowrap">
        <Stack gap={4} w={200}>
          {rows.length === 0 && <Text size="sm" c="dimmed">No LOVs yet.</Text>}
          {rows.map((r, i) => (
            <Button key={i} size="xs" variant={i === idx ? 'filled' : 'default'} onClick={() => setSel(i)}>{r.name || '(unnamed)'}</Button>
          ))}
        </Stack>
        {cur && (
          <Stack gap="xs" style={{ flex: 1 }}>
            <Group align="flex-end">
              <TextInput label="Name" value={cur.name} onChange={(e) => patch({ name: e.currentTarget.value })} />
              <NativeSelect label="Type" data={['static', 'sql']} value={cur.type} onChange={(e) => patch({ type: e.currentTarget.value })} />
              <Button color="red" variant="default" onClick={remove}>Delete LOV</Button>
            </Group>
            {cur.type === 'sql' ? (
              <SqlEditor value={cur.sql} onChange={(sql) => patch({ sql })} />
            ) : (
              <>
                <Table>
                  <Table.Thead><Table.Tr><Table.Th>Display</Table.Th><Table.Th>Return</Table.Th><Table.Th /></Table.Tr></Table.Thead>
                  <Table.Tbody>
                    {cur.static_values.map((v, i) => {
                      const set = (p: Partial<LOVRow>) => patch({ static_values: cur.static_values.map((x, j) => (j === i ? { ...x, ...p } : x)) })
                      return (
                        <Table.Tr key={i}>
                          <Table.Td><TextInput aria-label={`Display ${i + 1}`} value={v.display} onChange={(e) => set({ display: e.currentTarget.value })} /></Table.Td>
                          <Table.Td><TextInput aria-label={`Return ${i + 1}`} value={v.return} onChange={(e) => set({ return: e.currentTarget.value })} /></Table.Td>
                          <Table.Td>
                            <ActionIcon variant="subtle" color="red" aria-label={`Remove row ${i + 1}`} onClick={() => patch({ static_values: cur.static_values.filter((_, j) => j !== i) })}>x</ActionIcon>
                          </Table.Td>
                        </Table.Tr>
                      )
                    })}
                  </Table.Tbody>
                </Table>
                <Group><Button size="xs" variant="light" onClick={() => patch({ static_values: [...cur.static_values, { display: '', return: '' }] })}>Add row</Button></Group>
              </>
            )}
          </Stack>
        )}
      </Group>
    </Paper>
  )
}
