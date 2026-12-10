import { useState } from 'react'
import { FileInput, Text } from '@mantine/core'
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
  const pick = async (f: File | null) => {
    setErr('')
    if (!f) { set(''); return }
    setBusy(true)
    try {
      set((await uploadFile(ws, f)).id)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Upload failed')
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <FileInput id={item.name} value={null} onChange={pick} disabled={disabled || busy} clearable
        placeholder={value ? `Uploaded (${value})` : 'Choose file'} />
      {err && <Text size="xs" c="red">{err}</Text>}
    </>
  )
}
