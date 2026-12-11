import { useEffect, useRef, useState } from 'react'
import { Alert, Button, Group, Loader, Modal, Stack, Text } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import CodeMirror from '@uiw/react-codemirror'
import { yaml } from '@codemirror/lang-yaml'
import { ApiError } from '../../api/client'
import { usePage } from '../../render/PageView'
import { useUnsavedGuard } from '../../shell/leaveGuard'
import type { RegionProps } from '../../render/registry'
import { builderApi } from '../api'

const extensions = [yaml()]

/** Raw YAML editor (modal): edits one app file; saves with the loaded hash and closes the modal on success. */
export default function YamlEditor(_props: RegionProps) {
  const { values, closeDialog } = usePage()
  const path = values.P6_PATH ?? ''
  const file = useQuery({ queryKey: ['builder', 'file', path], queryFn: () => builderApi.file(path), enabled: path !== '', retry: false, gcTime: 0, staleTime: Infinity, refetchOnWindowFocus: false })
  const [content, setContent] = useState<string | null>(null)
  const [loaded, setLoaded] = useState<string | null>(null)
  const [hash, setHash] = useState('')
  const [saving, setSaving] = useState(false)
  const [stale, setStale] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Content and hash come from the first load and from an explicit Reload only, never from a background refetch.
  const seeded = useRef(false)
  useEffect(() => {
    if (file.data && !seeded.current) { seeded.current = true; setContent(file.data.content); setLoaded(file.data.content); setHash(file.data.hash) }
  }, [file.data])
  useUnsavedGuard(content !== loaded)

  if (path === '') return <Alert color="red">No file selected.</Alert>
  if (file.isError) return <Alert color="red">{file.error.message}</Alert>
  if (content === null) return <Loader size="sm" />

  const save = async () => {
    setSaving(true)
    setError(null)
    try {
      await builderApi.saveFile(path, content, hash)
      setLoaded(content)
      closeDialog({})
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) setStale(true)
      else setError(e instanceof Error ? e.message : 'Save failed')
    } finally {
      setSaving(false)
    }
  }
  const reload = async () => {
    setStale(false)
    setError(null)
    const r = await file.refetch()
    if (r.data) { setContent(r.data.content); setLoaded(r.data.content); setHash(r.data.hash) }
  }

  return (
    <Stack gap="xs">
      <Text size="sm" fw={500}>{path}</Text>
      <Modal opened={stale} onClose={() => setStale(false)} title="This file changed on disk">
        <Text size="sm" mb="md">Someone edited the file after you opened it. Reloading discards your unsaved changes.</Text>
        <Group justify="flex-end">
          <Button variant="default" onClick={() => setStale(false)}>Keep editing</Button>
          <Button color="red" onClick={() => { void reload() }}>Reload</Button>
        </Group>
      </Modal>
      {error && <Alert color="red" title="Could not save" withCloseButton onClose={() => setError(null)}>{error}</Alert>}
      <CodeMirror value={content} onChange={setContent} extensions={extensions} minHeight="300px" basicSetup={{ lineNumbers: true }} />
      <Group justify="flex-end">
        <Button variant="default" onClick={() => closeDialog({})}>Cancel</Button>
        <Button loading={saving} onClick={() => { void save() }}>Save</Button>
      </Group>
    </Stack>
  )
}
