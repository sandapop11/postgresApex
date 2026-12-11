import { useEffect, useReducer, useRef, useState } from 'react'
import { DndContext, DragOverlay, KeyboardSensor, PointerSensor, useSensor, useSensors, type DragEndEvent, type DragStartEvent } from '@dnd-kit/core'
import { Alert, Box, Loader, Paper, ScrollArea, Text } from '@mantine/core'
import { sortableKeyboardCoordinates } from '@dnd-kit/sortable'
import { useQuery } from '@tanstack/react-query'
import { usePage } from '../../render/PageView'
import { confirmDialog } from '../../render/ui'
import type { RegionProps } from '../../render/registry'
import { BUILDER_APP_KEY } from '../PageListRegion'
import { builderApi } from '../api'
import { PropertyPanel } from '../props/PropertyPanel'
import { designerReducer, initialDesigner, type Kind } from '../state/designer'
import { Canvas, dropAction, innermostCollision, type DragData } from './Canvas'
import { Palette } from './Palette'
import { Preview, reloadPreview } from './Preview'
import { SaveBar, SaveDialogs, useSave } from './SaveBar'
import { Tree } from './Tree'

const DESIGNER_PAGE = 2 // builder app pages (internal/builder/app/pages)
const YAML_PAGE = 6

/** The Page Designer: component tree | canvas (+ palette, preview) | property panel. The page of the target number is edited in a reducer. */
export default function PageDesigner({ region }: RegionProps) {
  const { values, openTarget, events } = usePage()
  const no = Number(values.P2_PAGE)
  const app = useQuery({ queryKey: BUILDER_APP_KEY, queryFn: builderApi.app, retry: false })
  const [state, dispatch] = useReducer(designerReducer, initialDesigner({ no }, ''))
  const [file, setFile] = useState('')
  const [loadedNo, setLoadedNo] = useState<number | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [previewOn, setPreviewOn] = useState(false)
  const frame = useRef<HTMLIFrameElement>(null)
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )
  const [dragging, setDragging] = useState<string | null>(null)

  // Fetched once per page number (and on explicit Reload), never by a query: a dev reload after a save
  // invalidates queries and must not replace the state being edited.
  const load = async (live: () => boolean = () => true) => {
    try {
      const doc = await builderApi.page(no)
      if (!live()) return
      dispatch({ type: 'loaded', page: doc.page, hash: doc.hash })
      setFile(doc.file)
      setLoadedNo(no)
      setLoadError(null)
    } catch (e) {
      if (live()) setLoadError(e instanceof Error ? e.message : 'Could not load the page')
    }
  }
  useEffect(() => {
    let live = true
    void load(() => live)
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [no])

  const s = useSave({
    no, state, dispatch, reload: () => load(),
    onSaved: (f, saved) => {
      setFile(f)
      reloadPreview(frame)
      // Renumbered: the designer follows the page to its new URL (saved, so reloading from the new number loses nothing).
      if (saved.no !== no) void openTarget({ page: DESIGNER_PAGE, items: { P2_PAGE: String(saved.no) } })
    },
  })

  // The YAML editor (a modal over this page) reports back through dialog_closed. If it changed the page file, show
  // the file: reload when nothing is unsaved here, otherwise offer the 409 choice (Reload discards / Keep editing).
  const latest = useRef({ state, showStale: s.showStale })
  latest.current = { state, showStale: s.showStale }
  useEffect(() => events.subscribe(async (ev) => {
    if (ev.type !== 'dialog_closed' || ev.region !== region.static_id) return
    let doc
    try { doc = await builderApi.page(no) } catch { return } // e.g. renumbered in YAML: the next save reports it
    const { state: cur, showStale } = latest.current
    if (doc.hash === cur.hash) return
    if (cur.dirty) { showStale(); return }
    dispatch({ type: 'loaded', page: doc.page, hash: doc.hash })
    setFile(doc.file)
  }), [events, no, region.static_id])

  const add = (kind: Exclude<Kind, 'page'>, type: string) => {
    const sel = state.selected
    const items = state.page.items ?? []
    const buttons = state.page.buttons ?? []
    const host =
      sel?.kind === 'region' ? sel.id
        : sel?.kind === 'item' ? items.find((i) => i.name === sel.id)?.region_static_id
          : sel?.kind === 'button' ? buttons.find((b) => b.static_id === sel.id)?.region_static_id
            : undefined
    const regionId = host ?? state.page.regions?.[0]?.static_id
    if ((kind === 'item' || kind === 'button') && !regionId) return
    dispatch({ type: 'add', kind, componentType: type, ...(kind === 'item' || kind === 'button' ? { regionId } : {}) })
  }
  const onDragStart = (e: DragStartEvent) => {
    const d = e.active.data.current as DragData | undefined
    setDragging(d ? (d.from === 'palette' ? `${d.kind}: ${d.type}` : d.id) : null)
  }
  const onDragEnd = (e: DragEndEvent) => {
    setDragging(null)
    const a = dropAction(e.active, e.over)
    if (a) dispatch(a)
  }

  if (!Number.isFinite(no)) return <Alert color="yellow">No page selected.</Alert>
  if (loadError) return <Alert color="red">{loadError}</Alert>
  if (loadedNo !== no || app.isPending) return <Loader size="sm" />
  if (app.isError) return <Alert color="red">{app.error.message}</Alert>

  const yaml = async () => {
    if (state.dirty && !(await confirmDialog('The YAML editor shows the file as last saved, without your unsaved changes here. Open it anyway?'))) return
    void openTarget({ page: YAML_PAGE, items: { P6_PATH: file } }, { region: region.static_id })
  }
  return (
    <Box>
      <SaveBar
        state={state} dispatch={dispatch} saving={s.saving} canSave={s.canSave} previewOn={previewOn}
        onSave={() => { void s.save() }} onYaml={() => { void yaml() }} onPreview={() => setPreviewOn((v) => !v)}
      />
      <SaveDialogs stale={s.stale} error={s.error} onReload={() => { void s.doReload() }} onCancel={s.dismissStale} onDismissError={s.dismissError} />
      <DndContext sensors={sensors} collisionDetection={innermostCollision} onDragStart={onDragStart} onDragEnd={onDragEnd} onDragCancel={() => setDragging(null)}>
        <div style={{ display: 'grid', gridTemplateColumns: '240px minmax(0, 1fr) 320px', gap: 8, alignItems: 'start' }}>
          <Paper withBorder p="xs">
            <Text size="xs" fw={700} mb={4}>COMPONENTS</Text>
            <ScrollArea h={260}><Tree page={state.page} selected={state.selected} dispatch={dispatch} /></ScrollArea>
            <Text size="xs" fw={700} my={4}>PALETTE</Text>
            <ScrollArea h={300}><Palette onAdd={add} /></ScrollArea>
          </Paper>
          <Paper withBorder>
            <Canvas page={state.page} selected={state.selected} dispatch={dispatch} />
            {previewOn && app.data && <Preview app={app.data} no={no} frameRef={frame} />}
          </Paper>
          <Paper withBorder p="xs">
            {app.data && <PropertyPanel state={state} dispatch={dispatch} app={app.data} />}
          </Paper>
        </div>
        <DragOverlay dropAnimation={null}>
          {dragging && <Paper withBorder px="xs" py={2} shadow="sm"><Text size="xs">{dragging}</Text></Paper>}
        </DragOverlay>
      </DndContext>
    </Box>
  )
}
