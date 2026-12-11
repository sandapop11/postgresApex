import { useEffect, useRef, useState, type Dispatch } from 'react'
import { Alert, Button, Group, Modal, Stack, Text } from '@mantine/core'
import { ApiError } from '../../api/client'
import { confirmDialog } from '../../render/ui'
import { useUnsavedGuard } from '../../shell/leaveGuard'
import { ReferenceLines } from '../PageListRegion'
import { builderApi } from '../api'
import type { DesignerAction, DesignerState, Sel } from '../state/designer'
import type { Page, Reference } from '../types'

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** The component whose item name or static id appears (as a whole word) in an import error message. */
export function findNamed(page: Page, message: string): Sel | null {
  const has = (id: string) => id !== '' && new RegExp(`(?<![\\w])${escapeRe(id)}(?![\\w])`).test(message)
  for (const i of page.items ?? []) if (has(i.name)) return { kind: 'item', id: i.name }
  const kinds = [
    ['region', page.regions], ['button', page.buttons], ['process', page.processes],
    ['validation', page.validations], ['computation', page.computations], ['da', page.dynamic_actions],
  ] as const
  for (const [kind, list] of kinds) for (const c of list ?? []) if (has(c.static_id)) return { kind, id: c.static_id }
  return null
}

function renumberMessage(from: number, to: number, refs: Reference[]) {
  return (
    <Stack gap={4}>
      <Text size="sm">Page {from} becomes page {to}. These still point at page {from}; they are not rewritten and will dangle:</Text>
      <ReferenceLines refs={refs} />
    </Stack>
  )
}

interface SaveOpts {
  no: number
  state: DesignerState
  dispatch: Dispatch<DesignerAction>
  /** Reload the page from disk (the 409 dialog's Reload). */
  reload: () => Promise<void>
  onSaved: (file: string, page: Page) => void
}

/**
 * Save with the loaded hash; keeps the 409 (stale) and 422/400 (invalid) outcomes; Ctrl/Cmd+S and an unsaved-changes
 * warning. A changed page number renumbers the page: when other places reference the old number, they are listed and
 * the save waits for confirmation (references are never rewritten).
 */
export function useSave({ no, state, dispatch, reload, onSaved }: SaveOpts) {
  const [saving, setSaving] = useState(false)
  const [stale, setStale] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const canSave = state.dirty && !saving

  const save = async () => {
    if (!canSave) return
    setSaving(true)
    setError(null)
    try {
      if (state.page.no !== no) {
        const refs = await builderApi.references(no)
        if (refs.length > 0 && !(await confirmDialog(renumberMessage(no, state.page.no, refs)))) return
      }
      const r = await builderApi.savePage(no, state.page, state.hash)
      dispatch({ type: 'saved', hash: r.hash, page: state.page })
      onSaved(r.file, state.page)
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) setStale(true)
      else {
        const msg = e instanceof Error ? e.message : 'Save failed'
        setError(msg)
        if (e instanceof ApiError && (e.status === 422 || e.status === 400)) {
          const sel = findNamed(state.page, msg)
          if (sel) dispatch({ type: 'select', sel })
        }
      }
    } finally {
      setSaving(false)
    }
  }

  const saveRef = useRef(save)
  saveRef.current = save
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's')) return
      e.preventDefault()
      // Property fields commit on blur: blur first so the pending edit is dispatched, then save the re-rendered state.
      if (document.activeElement instanceof HTMLElement) document.activeElement.blur()
      setTimeout(() => { void saveRef.current() }, 0)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useUnsavedGuard(state.dirty)

  const doReload = async () => { setStale(false); setError(null); await reload() }
  return {
    save, saving, canSave, stale, showStale: () => setStale(true), dismissStale: () => setStale(false), error,
    dismissError: () => setError(null), doReload,
  }
}

interface BarProps {
  state: DesignerState
  dispatch: Dispatch<DesignerAction>
  saving: boolean
  canSave: boolean
  previewOn: boolean
  onSave: () => void
  onYaml: () => void
  onPreview: () => void
}

export function SaveBar({ state, dispatch, saving, canSave, previewOn, onSave, onYaml, onPreview }: BarProps) {
  const sel = state.selected
  return (
    <Group gap="xs" mb="xs">
      <Button size="xs" disabled={!canSave} loading={saving} onClick={onSave} title="Ctrl+S">Save{state.dirty ? ' *' : ''}</Button>
      <Button size="xs" variant="default" disabled={state.past.length === 0} onClick={() => dispatch({ type: 'undo' })}>Undo</Button>
      <Button size="xs" variant="default" disabled={state.future.length === 0} onClick={() => dispatch({ type: 'redo' })}>Redo</Button>
      <Button size="xs" variant="default" color="red" disabled={!sel || sel.kind === 'page'} onClick={() => sel && dispatch({ type: 'remove', sel })}>Delete</Button>
      <Button size="xs" variant="default" onClick={onYaml}>YAML</Button>
      <Button size="xs" variant={previewOn ? 'filled' : 'default'} onClick={onPreview}>Preview</Button>
    </Group>
  )
}

export function SaveDialogs({ stale, error, onReload, onCancel, onDismissError }: {
  stale: boolean; error: string | null; onReload: () => void; onCancel: () => void; onDismissError: () => void
}) {
  return (
    <>
      <Modal opened={stale} onClose={onCancel} title="This page changed on disk">
        <Text size="sm" mb="md">Someone edited the file after you opened it. Reloading discards your unsaved changes.</Text>
        <Group justify="flex-end">
          <Button variant="default" onClick={onCancel}>Keep editing</Button>
          <Button color="red" onClick={onReload}>Reload</Button>
        </Group>
      </Modal>
      {error && <Alert color="red" title="Could not save" withCloseButton onClose={onDismissError} mb="xs">{error}</Alert>}
    </>
  )
}
