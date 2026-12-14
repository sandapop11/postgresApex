import { useRef, useState } from 'react'
import { Alert, Button, Group, Loader, Paper, Stack, Table, Tabs, Text, TextInput, Title } from '@mantine/core'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import type { RegionProps } from '../../render/registry'
import { confirmDialog, notify } from '../../render/ui'
import { builderApi } from '../api'
import type { StaticFile, StaticReference, StaticScope } from '../types'
import { SCOPE_TOKEN, formatSize } from './staticRefs'

const key = (scope: StaticScope) => ['builder', 'static', scope]
const errText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** The path a dropped / chosen file is stored under: `<prefix>/<name>`, prefix trimmed of slashes. */
export function uploadPath(prefix: string, name: string): string {
  const p = prefix.trim().replace(/^\/+|\/+$/g, '')
  return p ? `${p}/${name}` : name
}

function Row({ scope, base, file, onChanged, onBlocked }: {
  scope: StaticScope; base: string; file: StaticFile; onChanged(): void; onBlocked(path: string, refs: StaticReference[]): void
}) {
  const replace = useRef<HTMLInputElement>(null)
  const url = `${base}${file.path}`
  async function onReplace(f: File | undefined) {
    if (!f) return
    try {
      await builderApi.uploadStatic(scope, file.path, f)
      notify(`${file.path} replaced`)
      onChanged()
    } catch (e) { notify(errText(e), 'red') }
  }
  async function remove() {
    try {
      const refs = await builderApi.staticReferences(scope, file.path)
      onBlocked(file.path, [])
      if (refs.some((r) => r.kind === 'list')) { onBlocked(file.path, refs); return }
      const ok = await confirmDialog(refs.length
        ? <Stack gap={4}><Text size="sm">{file.path} is mentioned in:</Text>{refs.map((r) => <Text size="sm" key={r.where}>{r.where}</Text>)}<Text size="sm">Delete it anyway?</Text></Stack>
        : `Delete ${file.path}?`)
      if (!ok) return
      await builderApi.deleteStatic(scope, file.path)
      notify(`${file.path} deleted`)
      onChanged()
    } catch (e) { notify(errText(e), 'red') }
  }
  return (
    <Table.Tr>
      <Table.Td>{file.mime.startsWith('image/') && <img src={url} alt={file.path} height={24} />}</Table.Td>
      <Table.Td>{file.path}</Table.Td>
      <Table.Td>{file.mime}</Table.Td>
      <Table.Td>{formatSize(file.size)}</Table.Td>
      <Table.Td>
        <Group gap={4} wrap="nowrap">
          <Button size="compact-xs" variant="default" component="a" href={url} download={file.path.split('/').pop()} aria-label={`Download ${file.path}`}>Download</Button>
          <Button size="compact-xs" variant="default" aria-label={`Copy reference ${file.path}`}
            onClick={() => { void navigator.clipboard.writeText(SCOPE_TOKEN[scope] + file.path).then(() => notify('Reference copied')) }}>Copy reference</Button>
          <Button size="compact-xs" variant="default" aria-label={`Replace ${file.path}`} onClick={() => replace.current?.click()}>Replace</Button>
          <input ref={replace} type="file" hidden aria-label={`Replace file ${file.path}`} onChange={(e) => { void onReplace(e.currentTarget.files?.[0]); e.currentTarget.value = '' }} />
          <Button size="compact-xs" variant="default" color="red" aria-label={`Delete ${file.path}`} onClick={() => { void remove() }}>Delete</Button>
        </Group>
      </Table.Td>
    </Table.Tr>
  )
}

function ScopePanel({ scope }: { scope: StaticScope }) {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: key(scope), queryFn: () => builderApi.staticFiles(scope), retry: false, refetchOnWindowFocus: false })
  const [prefix, setPrefix] = useState('')
  const [busy, setBusy] = useState(false)
  const [blocked, setBlocked] = useState<{ path: string; refs: StaticReference[] } | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const refresh = () => { void qc.invalidateQueries({ queryKey: key(scope) }) }

  if (q.isError) return <Alert color="red">{q.error.message}</Alert>
  if (!q.data) return <Loader size="sm" />
  if (!q.data.configured) return <Text size="sm" c="dimmed">Start apx dev with --workspace-files &lt;dir&gt; to manage workspace files</Text>

  async function upload(files: File[]) {
    setBusy(true)
    try {
      for (const f of files) {
        try {
          await builderApi.uploadStatic(scope, uploadPath(prefix, f.name), f)
          notify(`${f.name} uploaded`)
        } catch (e) { notify(`${f.name}: ${errText(e)}`, 'red') }
      }
    } finally { setBusy(false); refresh() }
  }

  return (
    <Stack gap="xs">
      <Paper withBorder p="xs" onDragOver={(e) => e.preventDefault()} onDrop={(e) => { e.preventDefault(); void upload(Array.from(e.dataTransfer.files)) }}>
        <Group align="flex-end" gap="xs">
          <TextInput label="Folder prefix" aria-label="Folder prefix" placeholder="(optional) img" value={prefix} onChange={(e) => setPrefix(e.currentTarget.value)} />
          <Button loading={busy} onClick={() => input.current?.click()}>Upload files</Button>
          <input ref={input} type="file" multiple hidden aria-label="Upload files"
            onChange={(e) => { void upload(Array.from(e.currentTarget.files ?? [])); e.currentTarget.value = '' }} />
          <Text size="xs" c="dimmed">or drop files here</Text>
        </Group>
      </Paper>
      {blocked && (
        <Alert color="red" title={`${blocked.path} is in use`} withCloseButton onClose={() => setBlocked(null)}>
          <Text size="sm">Remove it from these file lists before deleting:</Text>
          {blocked.refs.map((r) => <Text size="sm" key={r.where}>{r.where}</Text>)}
        </Alert>
      )}
      {q.data.files.length === 0 ? <Text size="sm" c="dimmed">No files.</Text> : (
        <Table>
          <Table.Thead><Table.Tr><Table.Th /><Table.Th>Path</Table.Th><Table.Th>Type</Table.Th><Table.Th>Size</Table.Th><Table.Th /></Table.Tr></Table.Thead>
          <Table.Tbody>
            {q.data.files.map((f) => (
              <Row key={f.path} scope={scope} base={q.data.base} file={f} onChanged={refresh}
                onBlocked={(path, refs) => setBlocked(refs.length ? { path, refs } : null)} />
            ))}
          </Table.Tbody>
        </Table>
      )}
    </Stack>
  )
}

/** Static files of the builder-edited app (App files) and of the workspace (Workspace files). */
export default function StaticFilesEditor({ region }: RegionProps) {
  const [scope, setScope] = useState<StaticScope>('app')
  return (
    <Paper withBorder p="md">
      <Title order={4} mb="xs">{region.title || 'Static files'}</Title>
      <Alert color="yellow" p="xs" mb="xs">Static files are public. Never put secrets or customer data in them.</Alert>
      <Tabs value={scope} onChange={(v) => v && setScope(v as StaticScope)} mb="xs">
        <Tabs.List>
          <Tabs.Tab value="app">App files</Tabs.Tab>
          <Tabs.Tab value="workspace">Workspace files</Tabs.Tab>
        </Tabs.List>
      </Tabs>
      <ScopePanel key={scope} scope={scope} />
    </Paper>
  )
}
