import { useRef, useState } from 'react'
import { Button, Group } from '@mantine/core'
import type { ClientButton } from '../api/types'
import { usePage } from './PageView'
import { resolveNav } from './submit'

/**
 * Buttons of one region; without `region`, the page-level buttons (no region, or one that is not on the page).
 * A click fires the `click` event first; a dynamic action that cancels (confirm) stops the button's own action.
 * A button is disabled while its own click runs (DAs, redirect) and submit buttons while the page submits, so a
 * double click acts once.
 */
export function Buttons({ region }: { region?: string }) {
  const { page, hidden, disabled, submitting, events, submit, openTarget, getValues } = usePage()
  const [running, setRunning] = useState<ReadonlySet<string>>(new Set())
  const runningRef = useRef(new Set<string>())
  const known = new Set(page.regions.map((r) => r.static_id))
  const mine = page.buttons
    .filter((b) => (region ? b.region_static_id === region : !b.region_static_id || !known.has(b.region_static_id)))
    .filter((b) => !hidden.has(b.static_id))
    .sort((a, b) => a.seq - b.seq)
  if (mine.length === 0) return null

  const click = async (b: ClientButton) => {
    const id = b.static_id
    if (runningRef.current.has(id)) return
    runningRef.current.add(id)
    setRunning(new Set(runningRef.current))
    try {
      if (!(await events.emit({ type: 'click', name: id }))) return
      if (b.action === 'submit') await submit(id)
      else if (b.action === 'redirect') await openTarget(resolveNav(b.target, getValues()), { region: b.region_static_id })
    } finally {
      runningRef.current.delete(id)
      setRunning(new Set(runningRef.current))
    }
  }

  return (
    <Group mt="md" gap="xs">
      {mine.map((b) => (
        <Button key={b.static_id} variant={b.hot ? 'filled' : 'default'}
          disabled={disabled.has(b.static_id) || running.has(b.static_id) || (submitting && b.action === 'submit')}
          onClick={() => { void click(b) }}>
          {b.label}
        </Button>
      ))}
    </Group>
  )
}
