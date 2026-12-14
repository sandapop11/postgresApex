import { useState } from 'react'
import { ActionIcon, Button, Group, NativeSelect, Paper, Stack, Text, TextInput } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import { builderApi } from '../api'
import { SCOPE_TOKEN } from '../editors/staticRefs'

/** Token entries of both scopes that are not yet in `have`; workspace is empty when not configured. */
function Picker({ have, onAdd, onClose }: { have: string[]; onAdd(entry: string): void; onClose(): void }) {
  const app = useQuery({ queryKey: ['builder', 'static', 'app'], queryFn: () => builderApi.staticFiles('app'), retry: false })
  const ws = useQuery({ queryKey: ['builder', 'static', 'workspace'], queryFn: () => builderApi.staticFiles('workspace'), retry: false })
  const [pick, setPick] = useState('')
  const [url, setUrl] = useState('')
  if (app.isLoading || ws.isLoading) return <Text size="xs" c="dimmed">Loading files…</Text>
  const entries = [
    ...(app.data?.files ?? []).map((x) => SCOPE_TOKEN.app + x.path),
    ...(ws.data?.configured ? ws.data.files : []).map((x) => SCOPE_TOKEN.workspace + x.path),
  ].filter((e) => !have.includes(e))
  const chosen = pick || entries[0] || ''
  return (
    <Paper withBorder p="xs">
      <Stack gap="xs">
        <Group align="flex-end" gap="xs">
          <NativeSelect label="Pick a file" aria-label="Pick a file" data={entries} value={chosen} onChange={(e) => setPick(e.currentTarget.value)} />
          <Button size="compact-sm" disabled={chosen === ''} onClick={() => { onAdd(chosen); setPick('') }}>Add selected</Button>
        </Group>
        <Group align="flex-end" gap="xs">
          <TextInput label="URL" aria-label="URL" placeholder="https://…" value={url} onChange={(e) => setUrl(e.currentTarget.value)} />
          <Button size="compact-sm" disabled={!/^https:\/\/\S+$/.test(url.trim()) || have.includes(url.trim())} onClick={() => { onAdd(url.trim()); setUrl('') }}>Add URL</Button>
        </Group>
        <Button size="compact-xs" variant="subtle" onClick={onClose}>Close</Button>
      </Stack>
    </Paper>
  )
}

/** Ordered list of CSS / JavaScript file references (`#APP_FILES#…`, `#WORKSPACE_FILES#…`, `https://…`). */
export function FileListField({ label, value, onChange }: { label?: string; value: string[]; onChange(v: string[]): void }) {
  const [adding, setAdding] = useState(false)
  const move = (i: number, to: number) => {
    const next = value.slice()
    next.splice(to, 0, next.splice(i, 1)[0])
    onChange(next)
  }
  return (
    <Stack gap={4} role="group" aria-label={label}>
      {label && <Text size="sm" fw={500}>{label}</Text>}
      {value.map((entry, i) => (
        // Index in the key: a list loaded from YAML may hold the same entry twice.
        <Group key={`${i}:${entry}`} gap={4} wrap="nowrap">
          <Text size="xs" style={{ flex: 1, wordBreak: 'break-all' }}>{entry}</Text>
          <ActionIcon size="sm" variant="default" aria-label={`Move ${entry} up`} disabled={i === 0} onClick={() => move(i, i - 1)}>↑</ActionIcon>
          <ActionIcon size="sm" variant="default" aria-label={`Move ${entry} down`} disabled={i === value.length - 1} onClick={() => move(i, i + 1)}>↓</ActionIcon>
          <ActionIcon size="sm" variant="default" color="red" aria-label={`Remove ${entry}`} onClick={() => onChange(value.filter((_, j) => j !== i))}>×</ActionIcon>
        </Group>
      ))}
      {adding
        ? <Picker have={value} onAdd={(e) => { if (!value.includes(e)) onChange([...value, e]) }} onClose={() => setAdding(false)} />
        : <Button size="compact-xs" variant="light" style={{ alignSelf: 'flex-start' }} onClick={() => setAdding(true)}>Add file</Button>}
    </Stack>
  )
}
