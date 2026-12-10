import { useState } from 'react'
import { Alert, Group, Pagination, Paper, Table, Text, Title } from '@mantine/core'
import type { RegionProps } from '../render/registry'
import { CellRenderer } from './CellRenderer'
import { pageSizeOf, useRegionData } from './useRegionData'

/** Read-only table with server paging. settings: {page_size}. */
export function ReportRegion({ region, children }: RegionProps) {
  const size = pageSizeOf(region)
  const [pageIdx, setPageIdx] = useState(1)
  const { data, error } = useRegionData(region, { offset: (pageIdx - 1) * size, limit: size })
  const cols = data?.columns.filter((c) => !c.hidden) ?? []
  const pages = data ? Math.max(1, Math.ceil(data.total / size)) : 1
  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      {error && <Alert color="red">{error.message}</Alert>}
      <Table.ScrollContainer minWidth={300}>
        <Table striped highlightOnHover>
          <Table.Thead><Table.Tr>{cols.map((c) => <Table.Th key={c.name}>{c.heading}</Table.Th>)}</Table.Tr></Table.Thead>
          <Table.Tbody>
            {data?.rows.map((r, i) => (
              <Table.Tr key={i}>{cols.map((c) => <Table.Td key={c.name}><CellRenderer col={c} row={r} region={region.static_id} /></Table.Td>)}</Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {data && data.rows.length === 0 && <Text c="dimmed" size="sm" mt="xs">No data found</Text>}
      {data && pages > 1 && (
        <Group justify="space-between" mt="sm">
          <Text size="sm" c="dimmed">{data.total} rows</Text>
          <Pagination value={pageIdx} onChange={setPageIdx} total={pages} size="sm" />
        </Group>
      )}
      {children}
    </Paper>
  )
}
