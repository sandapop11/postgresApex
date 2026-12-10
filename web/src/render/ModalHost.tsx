import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Modal } from '@mantine/core'
import { ModalHostCtx, type ModalHostApi, type ModalOpen } from './modalContext'
import { PageHost } from './PageView'

interface Entry extends ModalOpen { id: number }

const histDepth = (): number => {
  const d = (window.history.state as { apxModal?: number } | null)?.apxModal
  return typeof d === 'number' ? d : 0
}

/**
 * Renders modal pages (mode "modal") over the current page, each with its own PageStore; modals can open modals.
 * Opening pushes a history entry tagged with the stack depth, so browser Back closes the top modal.
 */
export function ModalHost({ children }: { children: ReactNode }) {
  const [stack, setStack] = useState<Entry[]>([])
  const ref = useRef<Entry[]>([])
  const nextId = useRef(1)

  /**
   * Drops entries at index >= len. dialog_closed fires on the opener only when `items` is given
   * (close_dialog); cancelling (X, Escape, Back) just closes.
   */
  const shrinkTo = useCallback((len: number, items?: Record<string, string>) => {
    const removed = ref.current.slice(len)
    if (removed.length === 0) return
    ref.current = ref.current.slice(0, len)
    setStack(ref.current)
    if (items === undefined) return
    const e = removed[0]
    if (Object.keys(items).length > 0) e.opener.applyItems(items)
    void e.opener.events.emit({ type: 'dialog_closed', region: e.opener.region, items })
  }, [])

  const api = useMemo<ModalHostApi>(() => ({
    open: (m) => {
      ref.current = [...ref.current, { ...m, id: nextId.current++ }]
      setStack(ref.current)
      window.history.pushState({ apxModal: ref.current.length }, '')
    },
    closeAll: () => shrinkTo(0),
  }), [shrinkTo])

  useEffect(() => {
    const onPop = () => shrinkTo(Math.min(histDepth(), ref.current.length))
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [shrinkTo])

  const close = useCallback((id: number, items?: Record<string, string>) => {
    const idx = ref.current.findIndex((e) => e.id === id)
    if (idx < 0) return
    const n = ref.current.length - idx
    shrinkTo(idx, items)
    // Remove the history entries this stack level pushed (the popstate that follows is a no-op).
    if (histDepth() >= n) window.history.go(-n)
  }, [shrinkTo])

  return (
    <ModalHostCtx.Provider value={api}>
      {children}
      {stack.map((e) => (
        <Modal key={e.id} opened onClose={() => close(e.id)} title={e.page.title} size="lg"
          closeOnClickOutside={false} transitionProps={{ duration: 0 }}>
          <PageHost ws={e.ws} app={e.app} page={e.page} modal={{ close: (items) => close(e.id, items) }} showTitle={false} />
        </Modal>
      ))}
    </ModalHostCtx.Provider>
  )
}
