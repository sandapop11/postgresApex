import { useEffect, useState, type ReactNode } from 'react'
import { Loader } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import type { AppAssets } from '../api/types'
import { assetSignature, getAppAssets, loadAppAssets, reportAssetError, setFileBases } from '../render/assets'
import { reloadDocument } from '../render/pageScripts'

// Assets are global to the document: once an app's are loaded, only that app (unchanged) may run here.
let loaded: { key: string; sig: string; done: Promise<void> } | undefined

/** Test hook: forgets which app's assets were loaded in this document. */
export function resetAppAssetsGate(): void { loaded = undefined }

/** Loads the app's CSS/JS before rendering children. A different app or changed assets reload the document. */
export function AppAssetsGate({ ws, app, children }: { ws: string; app: string; children: ReactNode }) {
  const key = `${ws}/${app}`
  const q = useQuery({ queryKey: ['assets', ws, app], queryFn: () => getAppAssets(ws, app), retry: false, refetchOnWindowFocus: false })
  const [ready, setReady] = useState(false)

  useEffect(() => {
    let alive = true
    const done = () => { if (alive) setReady(true) }
    if (loaded && loaded.key !== key) { reloadDocument(); return }
    if (q.isError) { reportAssetError('app assets', q.error); done(); return }
    const data: AppAssets | undefined = q.data
    if (!data) return
    if (data.files) setFileBases(data.files)
    const sig = assetSignature(data)
    if (loaded) {
      if (loaded.sig !== sig) reloadDocument(); else void loaded.done.then(done)
      return () => { alive = false }
    }
    const p = loadAppAssets(data).catch((err) => reportAssetError('app assets', err))
    loaded = { key, sig, done: p }
    void p.then(done)
    return () => { alive = false }
  }, [key, q.data, q.isError, q.error])

  const switching = loaded !== undefined && loaded.key !== key
  return ready && !switching ? <>{children}</> : <Loader size="sm" m="md" />
}
