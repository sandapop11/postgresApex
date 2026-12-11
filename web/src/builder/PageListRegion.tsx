import { useEffect } from 'react'
import { Alert, Anchor, Button, Group, Loader, Paper, Stack, Table, Text, Title } from '@mantine/core'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { usePage } from '../render/PageView'
import { confirmDialog, notify } from '../render/ui'
import type { RegionProps } from '../render/registry'
import { builderApi } from './api'
import type { PageInfo, Reference } from './types'

export const BUILDER_APP_KEY = ['builder', 'app'] as const

// Pages of the builder app itself (internal/builder/app/pages).
const DESIGNER_PAGE = 2
const CREATE_PAGE = 5
const YAML_PAGE = 6

/** The references to a page (GET page/{no}/references), one line each, for a delete or renumber confirmation. */
export function ReferenceLines({ refs }: { refs: Reference[] }) {
  return (
    <>
      {refs.map((r, i) => (
        <Text key={i} size="sm"><b>{r.file}</b> {r.where}{r.detail ? `: ${r.detail}` : ''}</Text>
      ))}
    </>
  )
}

function deleteMessage(p: PageInfo, refs: Reference[]) {
  if (refs.length === 0) return `Delete page ${p.no} (${p.title || p.alias})? Its file ${p.file} is removed.`
  return (
    <Stack gap={4}>
      <Text size="sm">Page {p.no} ({p.title || p.alias}) is still referenced. Deleting it leaves these dangling:</Text>
      <ReferenceLines refs={refs} />
    </Stack>
  )
}

/** Page list of the builder app: open in the designer, delete (after showing references), create, edit YAML. */
export default function PageListRegion({ region }: RegionProps) {
  const { events, openTarget } = usePage()
  const qc = useQueryClient()
  const app = useQuery({ queryKey: BUILDER_APP_KEY, queryFn: builderApi.app, retry: false })

  const from = { region: region.static_id }
  const open = (no: number) => { void openTarget({ page: DESIGNER_PAGE, items: { P2_PAGE: String(no) } }, from) }

  // Create-page and YAML modals report back through dialog_closed: reload the list; a created page (P2_PAGE) opens in the designer.
  useEffect(() => events.subscribe((ev) => {
    if (ev.type === 'dialog_closed' && ev.region === region.static_id) {
      void qc.invalidateQueries({ queryKey: BUILDER_APP_KEY })
      const created = ev.items?.P2_PAGE
      if (created) open(Number(created))
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }), [events, qc, region.static_id])

  const create = () => { void openTarget({ page: CREATE_PAGE }, from) }
  const editYaml = (file: string) => { void openTarget({ page: YAML_PAGE, items: { P6_PATH: file } }, from) }

  const remove = async (p: PageInfo) => {
    try {
      const refs = await builderApi.references(p.no)
      if (!(await confirmDialog(deleteMessage(p, refs)))) return
      await builderApi.deletePage(p.no, p.hash, refs.length > 0)
      notify(`Page ${p.no} deleted`)
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Delete failed', 'red')
    }
    void qc.invalidateQueries({ queryKey: BUILDER_APP_KEY })
  }

  return (
    <Paper withBorder p="md">
      <Group justify="space-between" mb="xs">
        <Title order={4}>{region.title || 'Pages'}</Title>
        <Button onClick={create}>Create page</Button>
      </Group>
      {app.isPending && <Loader size="sm" />}
      {app.isError && <Alert color="red">{app.error.message}</Alert>}
      {app.data && (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>No</Table.Th><Table.Th>Alias</Table.Th><Table.Th>Title</Table.Th>
              <Table.Th>Mode</Table.Th><Table.Th>File</Table.Th><Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {app.data.pages.map((p) => (
              <Table.Tr key={p.no}>
                <Table.Td>{p.no}</Table.Td>
                <Table.Td>{p.alias}</Table.Td>
                <Table.Td>{p.title}</Table.Td>
                <Table.Td>{p.mode || 'normal'}</Table.Td>
                <Table.Td>
                  {p.file} <Anchor component="button" type="button" size="sm" onClick={() => editYaml(p.file)}>Edit YAML</Anchor>
                </Table.Td>
                <Table.Td>
                  <Group gap="xs" justify="flex-end">
                    <Button size="xs" variant="default" onClick={() => open(p.no)}>Open</Button>
                    <Button size="xs" variant="default" color="red" onClick={() => { void remove(p) }}>Delete</Button>
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
    </Paper>
  )
}
