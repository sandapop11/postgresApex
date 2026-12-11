import { useEffect, useRef } from 'react'
import { useLocation, useNavigate, type NavigateFunction } from 'react-router-dom'
import { confirmDialog } from '../render/ui'

/**
 * Unsaved-changes guard for in-app navigation. The router is a BrowserRouter (no data router, so no useBlocker):
 * editors register whether they are dirty; nav links and logout ask through confirmLeave(); a popstate listener
 * installed before the router's own undoes Back/Forward to another route until the user confirms.
 */
const checks = new Set<() => boolean>()

export const LEAVE_MESSAGE = 'You have unsaved changes. Leave this page and discard them?'

export function hasUnsavedChanges(): boolean {
  for (const c of checks) if (c()) return true
  return false
}

/** True when nothing is unsaved, or the user confirms discarding it. */
export async function confirmLeave(): Promise<boolean> {
  return !hasUnsavedChanges() || confirmDialog(LEAVE_MESSAGE)
}

/** While `dirty`: in-app navigation asks first, and so does closing or reloading the tab (beforeunload). */
export function useUnsavedGuard(dirty: boolean) {
  const ref = useRef(dirty)
  ref.current = dirty
  useEffect(() => {
    const check = () => ref.current
    checks.add(check)
    return () => { checks.delete(check) }
  }, [])
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = '' }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])
}

/** Click handler for a router link to `to`: while something is unsaved, confirm first and navigate only then. */
export function guardLinkClick(navigate: NavigateFunction, to: string) {
  return (e: { preventDefault(): void; button?: number; metaKey?: boolean; ctrlKey?: boolean; shiftKey?: boolean; altKey?: boolean }) => {
    // A modified click opens a new tab: nothing is lost here.
    if (!hasUnsavedChanges() || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    void confirmLeave().then((ok) => { if (ok) navigate(to) })
  }
}

// --- Browser Back / Forward ---------------------------------------------------------------------------------------

interface Shown { href: string; state: unknown; navigate: NavigateFunction }
/** The route the app shows (kept by <LeaveGuardTracker/>); history.state.idx is react-router's entry index. */
let shown: Shown | null = null
/** popstate events caused by our own history.go() that the router must not see. */
let swallow = 0
/** A confirmed history move that the router must see. */
let pass = 0

const hrefOf = (l: { pathname: string; search: string }) => l.pathname + l.search
const idxOf = (state: unknown) => {
  const i = (state as { idx?: unknown } | null)?.idx
  return typeof i === 'number' ? i : undefined
}

function onPopState(e: PopStateEvent) {
  if (swallow > 0) { swallow--; e.stopImmediatePropagation(); return }
  if (pass > 0) { pass--; return }
  if (!shown || !hasUnsavedChanges()) return
  const to = hrefOf(window.location)
  if (to === shown.href) return // same route (Back closing a modal page): nothing unmounts
  // Keep the router (and the modal host) on the current route, and put the address bar back.
  e.stopImmediatePropagation()
  const target = shown
  const from = idxOf(target.state)
  const at = idxOf(e.state)
  const delta = from !== undefined && at !== undefined && from !== at ? from - at : undefined
  if (delta !== undefined) {
    swallow++
    window.history.go(delta)
  } else {
    window.history.pushState(target.state, '', target.href)
  }
  void confirmDialog(LEAVE_MESSAGE).then((ok) => {
    if (!ok) return
    if (delta !== undefined) {
      pass++
      window.history.go(-delta)
    } else {
      target.navigate(to)
    }
  })
}

let installed = false
/**
 * Installs the Back/Forward guard. Call before the router mounts: the listener must run before react-router's
 * (registration order, and capture) so it can stop the event.
 */
export function installLeaveGuard() {
  if (installed) return
  installed = true
  window.addEventListener('popstate', onPopState, true)
}

/** Records the route on screen, for the Back/Forward guard. Render once inside the router. */
export function LeaveGuardTracker() {
  const location = useLocation()
  const navigate = useNavigate()
  useEffect(() => {
    shown = { href: hrefOf(location), state: window.history.state, navigate }
  }, [location, navigate])
  return null
}
