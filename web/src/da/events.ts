import type { FieldError, Nav, SubmitResult } from '../api/types'

/** Events that dynamic actions listen to. `depth` counts engine-caused change cascades. */
export type DAEvent =
  | { type: 'load' }
  | { type: 'change'; name: string; depth: number }
  | { type: 'click'; name: string }
  | { type: 'dialog_closed'; region?: string; items?: Record<string, string> }

/** A listener returns false to say "stop" (e.g. the user cancelled a confirm). */
export type DAListener = (ev: DAEvent) => Promise<boolean | void> | boolean | void

export interface DAEvents {
  /** Runs every listener in subscription order; resolves false if any returned false. */
  emit(ev: DAEvent): Promise<boolean>
  subscribe(fn: DAListener): () => void
}

export function createEvents(): DAEvents {
  const ls = new Set<DAListener>()
  return {
    async emit(ev) {
      let ok = true
      for (const l of [...ls]) {
        if ((await l(ev)) === false) ok = false
      }
      return ok
    },
    subscribe(fn) {
      ls.add(fn)
      return () => { ls.delete(fn) }
    },
  }
}

/** The stable, function-only part of the page store that the DA engine and submit flow use. */
export interface PageActions {
  ws: string
  app: string
  pageNo: number
  /** Always the latest values, including changes made earlier in the same tick. */
  getValues: () => Record<string, string>
  /** Sets one value; fires a `change` event when it differs. `depth` is the DA cascade depth. */
  setValue: (name: string, value: string, depth?: number) => void
  /** Applies server-returned items without firing `change`. */
  applyItems: (items: Record<string, string>) => void
  setHidden: (name: string, on: boolean) => void
  setDisabled: (name: string, on: boolean) => void
  refreshRegion: (id: string) => Promise<void>
  /** Submits the page; undefined when it did not reach the server (client validation, network error). */
  submit: (button: string) => Promise<SubmitResult | undefined>
  /** Navigates to the target, or opens it as a modal when the target page is modal. */
  openTarget: (nav: Nav | undefined, from?: { region?: string }) => Promise<void>
  confirm: (message: string) => Promise<boolean>
  notify: (message: string, color?: string) => void
  setErrors: (e: FieldError[]) => void
  setPageErrors: (e: string[]) => void
  /** Closes the modal this page is shown in (no-op on a normal page), returning items to the opener. */
  closeDialog: (items: Record<string, string>) => void
  events: DAEvents
}
