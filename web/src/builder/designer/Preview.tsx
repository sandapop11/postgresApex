import type { RefObject } from 'react'
import type { BuilderApp } from '../types'

/** Live preview of the page in the target app; the owner reloads it through `frameRef` after a save. */
export function Preview({ app, no, frameRef }: { app: BuilderApp; no: number; frameRef: RefObject<HTMLIFrameElement> }) {
  return (
    <iframe
      ref={frameRef} title="Preview" data-testid="preview"
      src={`/w/${app.workspace}/app/${app.app_id}/page/${no}`}
      style={{ width: '100%', height: '100%', minHeight: 360, border: '1px solid var(--mantine-color-gray-4)' }}
    />
  )
}

export function reloadPreview(frameRef: RefObject<HTMLIFrameElement>) {
  try { frameRef.current?.contentWindow?.location.reload() } catch { /* cross-origin or detached frame: nothing to reload */ }
}
