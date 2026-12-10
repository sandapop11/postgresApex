import { useState } from 'react'
import { Button, FileInput, Group, Text } from '@mantine/core'
import { uploadFile } from '../api/client'
import { usePage } from '../render/PageView'
import type { ItemProps } from '../render/registry'
import { useItem } from './useItem'

/** Uploads the chosen file immediately and stores the returned file id. */
export function FileItem({ item }: ItemProps) {
  const { ws } = usePage()
  const { value, set, disabled } = useItem(item)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [name, setName] = useState('')
  const pick = async (f: File | null) => {
    setErr('')
    if (!f) return
    setBusy(true)
    try {
      set((await uploadFile(ws, f)).id)
      setName(f.name)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Upload failed')
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <FileInput id={item.name} value={null} onChange={pick} disabled={disabled || busy}
        placeholder={busy ? 'Uploading...' : 'Choose file'} />
      {value !== '' && (
        <Group gap="xs" mt={4}>
          <Text size="sm">Uploaded: {name || value}</Text>
          {!disabled && <Button variant="subtle" size="compact-xs" onClick={() => { setName(''); set('') }}>Clear</Button>}
        </Group>
      )}
      {err && <Text size="xs" c="red" role="alert">{err}</Text>}
    </>
  )
}
