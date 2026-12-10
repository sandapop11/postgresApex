import { createContext, useContext } from 'react'
import type { ClientPage } from '../api/types'
import type { PageActions } from '../da/events'

export interface ModalOpen {
  ws: string
  app: string
  page: ClientPage
  /** The page store that opened the modal; it receives dialog_closed when the modal closes. */
  opener: Pick<PageActions, 'events' | 'applyItems'> & { region?: string }
}

export interface ModalHostApi {
  open: (m: ModalOpen) => void
  closeAll: () => void
}

export const ModalHostCtx = createContext<ModalHostApi | null>(null)

/** null outside a <ModalHost>; callers then navigate normally. */
export const useModalHost = (): ModalHostApi | null => useContext(ModalHostCtx)

/** Passed to a modal page's store so close_dialog can close it. */
export interface ModalCtl {
  close: (items: Record<string, string>) => void
}
