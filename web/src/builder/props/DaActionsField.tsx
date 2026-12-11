import type { ReactNode } from 'react'
import { ActionIcon, Button, Group, Input, NativeSelect, Paper, Stack } from '@mantine/core'
import type { DAAction } from '../types'
import { daActionFields, daActionNames } from './daActions'
import type { Field } from './fields'

type Bag = Record<string, unknown>
/** Renders one settings field (the property panel's editor), committing its new value. */
export type RenderField = (field: Field, value: unknown, commit: (v: unknown) => void, key: string) => ReactNode

const bySeq = (a: DAAction, b: DAAction) => (a.seq ?? 0) - (b.seq ?? 0)
const OTHER: Field = { key: 'other', label: 'Other settings (JSON)', kind: 'json' }

/**
 * The actions of a dynamic action, in seq order: add, remove, move up/down; per action its type, branch and the
 * settings that type reads (daActionSchemas). Settings the type does not use are kept and edited as JSON.
 */
export function DaActionsField({ label, value, onCommit, renderField }: {
  label: string; value: unknown; onCommit(v: DAAction[] | undefined): void; renderField: RenderField
}) {
  const actions = (Array.isArray(value) ? [...(value as DAAction[])] : []).sort(bySeq)
  const commit = (next: DAAction[]) => onCommit(next.length ? next : undefined)
  const renumber = (next: DAAction[]) => commit(next.map((a, i) => ({ ...a, seq: (i + 1) * 10 })))
  const replace = (i: number, a: DAAction) => commit(actions.map((x, j) => (j === i ? a : x)))
  const withSettings = (a: DAAction, settings: Bag): DAAction => {
    const next: DAAction = { ...a, settings }
    if (Object.keys(settings).length === 0) delete next.settings
    return next
  }
  const move = (i: number, d: -1 | 1) => {
    const next = [...actions]
    next[i] = actions[i + d]
    next[i + d] = actions[i]
    renumber(next)
  }
  const add = () => {
    const last = actions.reduce((m, a) => Math.max(m, a.seq ?? 0), 0)
    commit([...actions, { seq: last + 10, action: 'show' }])
  }

  return (
    <Input.Wrapper label={label}>
      <Stack gap={6}>
        {actions.map((a, i) => {
          const settings = (a.settings ?? {}) as Bag
          const fields = daActionFields(a.action, settings)
          const known = new Set(fields.map((f) => f.key))
          const other = Object.fromEntries(Object.entries(settings).filter(([k]) => !known.has(k)))
          const setSetting = (key: string, v: unknown) => {
            const next = { ...settings, [key]: v }
            if (v === undefined) delete next[key]
            replace(i, withSettings(a, next))
          }
          const setOther = (v: unknown) => {
            const keep = Object.fromEntries(Object.entries(settings).filter(([k]) => known.has(k)))
            const extra = v && typeof v === 'object' && !Array.isArray(v) ? (v as Bag) : {}
            replace(i, withSettings(a, { ...keep, ...extra }))
          }
          const n = i + 1
          const names = daActionNames.includes(a.action) ? daActionNames : [...daActionNames, a.action]
          return (
            <Paper key={i} withBorder p={6} data-testid={`da-action-${n}`}>
              <Stack gap={4}>
                <Group gap={4} wrap="nowrap" align="flex-end">
                  <NativeSelect label={`Action ${n}`} data={names} value={a.action} style={{ flex: 1 }}
                    onChange={(e) => replace(i, { ...a, action: e.currentTarget.value })} />
                  <NativeSelect label="Branch" data={['true', 'false']} value={a.branch === 'false' ? 'false' : 'true'}
                    onChange={(e) => {
                      // true is the default: written only as false
                      const next: DAAction = { ...a, branch: 'false' }
                      if (e.currentTarget.value !== 'false') delete next.branch
                      replace(i, next)
                    }} />
                  <ActionIcon variant="subtle" aria-label={`Move action ${n} up`} disabled={i === 0} onClick={() => move(i, -1)}>{'▲'}</ActionIcon>
                  <ActionIcon variant="subtle" aria-label={`Move action ${n} down`} disabled={i === actions.length - 1} onClick={() => move(i, 1)}>{'▼'}</ActionIcon>
                  <ActionIcon variant="subtle" color="red" aria-label={`Remove action ${n}`} onClick={() => commit(actions.filter((_, j) => j !== i))}>{'✕'}</ActionIcon>
                </Group>
                {fields.map((f) => renderField(f, settings[f.key], (v) => setSetting(f.key, v), `${n}.${f.key}`))}
                {renderField(OTHER, Object.keys(other).length ? other : undefined, setOther, `${n}.${OTHER.key}`)}
              </Stack>
            </Paper>
          )
        })}
        <Button size="xs" variant="default" onClick={add}>Add action</Button>
      </Stack>
    </Input.Wrapper>
  )
}
