import { useEffect, useRef, useState } from 'react'
import { Button, Group, Loader, Modal, ScrollArea, Stack, Text, TextInput, UnstyledButton } from '@mantine/core'
import { getLov } from '../api/client'
import type { LOVResult } from '../api/types'
import { usePage } from '../render/PageView'
import type { ItemProps } from '../render/registry'
import { errText, parentItems, useItem } from './useItem'

const PAGE = 20

/** Searchable modal list backed by getLov, with paging. settings: {parent_items}. */
export function PopupLovItem({ item }: ItemProps) {
  const { ws, app, pageNo, values } = usePage()
  const { value, set, disabled } = useItem(item)
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [offset, setOffset] = useState(0)
  const [res, setRes] = useState<LOVResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [lookupError, setLookupError] = useState('')
  const [shown, setShown] = useState<{ v: string; d: string } | null>(null)
  const timer = useRef<number | undefined>(undefined)

  const bind = () => Object.fromEntries(parentItems(item).map((p) => [p, values[p] ?? '']))

  useEffect(() => {
    if (!open) return
    let live = true
    setLoading(true)
    setError('')
    getLov(ws, app, pageNo, item.name, { items: bind(), search: query, offset, limit: PAGE })
      .then((r) => { if (live) setRes(r) })
      .catch((e) => { if (live) { setRes({ rows: [], more: false }); setError(errText(e)) } })
      .finally(() => { if (live) setLoading(false) })
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, query, offset, ws, app, pageNo, item.name])

  useEffect(() => () => window.clearTimeout(timer.current), [])

  // Display text for a value we did not pick ourselves (e.g. a default): look it up via the LOV.
  useEffect(() => {
    if (value === '' || shown?.v === value) return
    let live = true
    setLookupError('')
    getLov(ws, app, pageNo, item.name, { items: bind(), limit: 500 })
      .then((r) => { if (live) setShown({ v: value, d: r.rows.find((x) => x.return === value)?.display ?? value }) })
      .catch((e) => { if (live) { setShown({ v: value, d: value }); setLookupError(errText(e)) } })
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value, ws, app, pageNo, item.name])

  const onSearch = (s: string) => {
    setSearch(s)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => { setOffset(0); setQuery(s) }, 300)
  }
  const choose = (v: string, d: string) => { setShown({ v, d }); set(v); setOpen(false) }

  return (
    <>
      <Group gap="xs" wrap="nowrap">
        <TextInput id={item.name} readOnly disabled={disabled} style={{ flex: 1, cursor: 'pointer' }} placeholder="Select..."
          value={value === '' ? '' : shown?.v === value ? shown.d : value} onClick={() => !disabled && setOpen(true)} />
        {value !== '' && !disabled && <Button variant="subtle" size="compact-sm" onClick={() => { setShown(null); set('') }}>Clear</Button>}
      </Group>
      {lookupError && <Text size="xs" c="red" role="alert">{lookupError}</Text>}
      <Modal opened={open} onClose={() => setOpen(false)} title={item.label || item.name}>
        <Stack gap="xs">
          <TextInput aria-label="Search" placeholder="Search..." value={search} data-autofocus
            onChange={(e) => onSearch(e.currentTarget.value)} rightSection={loading ? <Loader size="xs" /> : null} />
          <ScrollArea.Autosize mah={320}>
            <Stack gap={0}>
              {res?.rows.map((r) => (
                <UnstyledButton key={r.return} py={6} px="xs" onClick={() => choose(r.return, r.display)}>{r.display}</UnstyledButton>
              ))}
              {error && <Text c="red" size="sm" role="alert">{error}</Text>}
              {res && !error && res.rows.length === 0 && <Text c="dimmed" size="sm">No matches</Text>}
            </Stack>
          </ScrollArea.Autosize>
          <Group justify="space-between">
            <Button variant="default" size="xs" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE))}>Previous</Button>
            <Button variant="default" size="xs" disabled={!res?.more} onClick={() => setOffset(offset + PAGE)}>Next</Button>
          </Group>
        </Stack>
      </Modal>
    </>
  )
}
