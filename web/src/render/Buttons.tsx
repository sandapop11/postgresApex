import { useRef, useState } from 'react'
import { Button, Group } from '@mantine/core'
import type { ClientButton } from '../api/types'
import { usePage } from './PageView'
import { inSlot } from './slots'
import { resolveNav } from './submit'

/**
 * One button. A click fires the `click` event first; a dynamic action that cancels (confirm) stops the button's
 * own action. The button is disabled while its own click runs (DAs, redirect) and submit buttons while the page
 * submits, so a double click acts once.
 */
export function PageButton({ button: b }: { button: ClientButton }) {
  const { disabled, submitting, events, submit, openTarget, getValues } = usePage()
  const [running, setRunning] = useState(false)
  const runningRef = useRef(false)

  const click = async () => {
    if (runningRef.current) return
    runningRef.current = true
    setRunning(true)
    try {
      if (!(await events.emit({ type: 'click', name: b.static_id }))) return
      if (b.action === 'submit') await submit(b.static_id)
      else if (b.action === 'redirect') await openTarget(resolveNav(b.target, getValues()), { region: b.region_static_id })
    } finally {
      runningRef.current = false
      setRunning(false)
    }
  }

  return (
    <Button variant={b.hot ? 'filled' : 'default'}
      disabled={disabled.has(b.static_id) || running || (submitting && b.action === 'submit')}
      onClick={() => { void click() }}>
      {b.label}
    </Button>
  )
}

/**
 * Buttons of one region that sit below its content (no slot position; slotted ones go to RegionSlotBar);
 * without `region`, the page-level buttons (no region, or one that is not on the page), whatever their position.
 */
export function Buttons({ region }: { region?: string }) {
  const { page, hidden } = usePage()
  const known = new Set(page.regions.map((r) => r.static_id))
  const mine = page.buttons
    .filter((b) => (region ? b.region_static_id === region && !inSlot(b) : !b.region_static_id || !known.has(b.region_static_id)))
    .filter((b) => !hidden.has(b.static_id))
    .sort((a, b) => a.seq - b.seq)
  if (mine.length === 0) return null
  return (
    <Group mt="md" gap="xs">
      {mine.map((b) => <PageButton key={b.static_id} button={b} />)}
    </Group>
  )
}
