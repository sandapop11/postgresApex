import { useState } from 'react'
import { Alert, Badge, Button, Code, Group, Stack, Text } from '@mantine/core'
import CodeMirror from '@uiw/react-codemirror'
import { sql } from '@codemirror/lang-sql'
import { builderApi } from '../api'
import type { SqlCheck } from '../types'

const extensions = [sql()]

/** 1-based character `position` of `text` as "line L, col C". */
export function lineCol(text: string, position: number): string {
  const chars = Array.from(text).slice(0, Math.max(0, position - 1))
  const line = chars.filter((c) => c === '\n').length + 1
  const col = chars.length - (chars.lastIndexOf('\n') + 1) + 1
  return `line ${line}, col ${col}`
}

/** CodeMirror SQL editor with a server-side "Validate" (prepares the SQL; shows columns and binds, or the error with its position). */
export function SqlEditor({ value, onChange, onBlur }: { value: string; onChange(v: string): void; onBlur?: () => void }) {
  const [check, setCheck] = useState<(SqlCheck & { sql: string }) | null>(null)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState('')

  async function validate() {
    setBusy(true)
    setFailure('')
    try {
      setCheck({ ...(await builderApi.validateSql(value)), sql: value })
    } catch (e) {
      setCheck(null)
      setFailure(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Stack gap={4}>
      <CodeMirror value={value} onChange={onChange} onBlur={onBlur} extensions={extensions} minHeight="80px" basicSetup={{ lineNumbers: true }} />
      <Group gap="xs">
        <Button size="compact-xs" variant="light" loading={busy} onClick={validate}>Validate</Button>
      </Group>
      {failure && <Alert color="red" p="xs">{failure}</Alert>}
      {check?.ok && (
        <Stack gap={4}>
          <Group gap={4}>
            {check.columns.map((c) => (
              <Badge key={c.name} variant="light" size="sm" title={c.type} tt="none"><span>{c.name}</span></Badge>
            ))}
          </Group>
          {check.binds.length > 0 && <Text size="xs" c="dimmed">Binds: {check.binds.map((b) => ':' + b).join(', ')}</Text>}
        </Stack>
      )}
      {check && !check.ok && (
        <Alert color="red" p="xs">
          <Text size="sm">{check.error}</Text>
          {check.position > 0 && <Text size="xs">at <Code>{lineCol(check.sql, check.position)}</Code></Text>}
        </Alert>
      )}
    </Stack>
  )
}
