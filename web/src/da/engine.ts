import { runProcess } from '../api/client'
import type { ClientDA, ClientPage, DAAction, Nav } from '../api/types'
import { applyResult, resolveNav } from '../render/submit'
import type { DAEvent, PageActions } from './events'

/** Max change->change cascade depth; deeper engine-caused changes are ignored. */
export const MAX_DEPTH = 5

const list = (v: unknown): string[] => {
  if (Array.isArray(v)) return v.map(String).filter(Boolean)
  if (typeof v === 'string') return v.split(/[,:]/).map((s) => s.trim()).filter(Boolean)
  return []
}
const str = (v: unknown): string => (v == null ? '' : String(v))
const same = (a: string, b: string | undefined) => a.toUpperCase() === (b ?? '').toUpperCase()

/** Developer-authored metadata only (never item values): `expr` is evaluated with `values` in scope. */
function evalExpr(expr: string, values: Record<string, string>): unknown {
  return new Function('values', 'return (' + expr + ')')(values)
}

export function conditionHolds(cond: Record<string, unknown> | undefined, values: Record<string, string>): boolean {
  if (!cond || !cond.type) return true
  const v = (name: unknown) => values[str(name)] ?? ''
  switch (cond.type) {
    case 'item_equals': return v(cond.item) === str(cond.value)
    case 'item_not_null': return v(cond.item) !== ''
    case 'js':
      try { return !!evalExpr(str(cond.expression), values) } catch (e) { console.error('DA condition failed', e); return false }
    default: return false
  }
}

function matches(da: ClientDA, ev: DAEvent): boolean {
  if (da.event !== ev.type) return false
  const sel = da.selector
  switch (ev.type) {
    case 'load': return sel.type === 'page'
    case 'change': return sel.type === 'item' && same(ev.name, sel.name)
    case 'click': return sel.type === 'button' && same(ev.name, sel.name)
    case 'dialog_closed': return sel.type === 'page' || (sel.type === 'region' && same(ev.region ?? '', sel.name))
  }
}

function pick(values: Record<string, string>, names: string[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const n of names) out[n] = values[n] ?? ''
  return out
}

/** The `api` object handed to developer JavaScript (JS dynamic actions and page `js_onload`). */
export function jsApi(store: PageActions, depth: number) {
  return {
    setValue: (n: string, v: string) => store.setValue(n, v, depth + 1),
    refresh: (r: string) => store.refreshRegion(r),
    submit: (b: string) => store.submit(b),
  }
}

/** Runs one action; returns false to stop the remaining actions (cancelled confirm, failed submit/process). */
async function runAction(a: DAAction, store: PageActions, depth: number): Promise<boolean> {
  const s = a.settings ?? {}
  const names = [...list(s.items), ...list(s.regions), ...list(s.buttons)]
  switch (a.action) {
    case 'show': names.forEach((n) => store.setHidden(n, false)); break
    case 'hide': names.forEach((n) => store.setHidden(n, true)); break
    case 'enable': names.forEach((n) => store.setDisabled(n, false)); break
    case 'disable': names.forEach((n) => store.setDisabled(n, true)); break
    case 'clear': list(s.items).forEach((n) => store.setValue(n, '', depth + 1)); break
    case 'set_value': {
      const targets = list(s.items).length ? list(s.items) : list(s.item)
      const source = str(s.source) || 'static'
      if (source === 'process') {
        const res = await runProcess(store.ws, store.app, store.pageNo, str(s.process), pick(store.getValues(), list(s.items_to_submit)))
        res.messages?.forEach((m) => store.notify(m))
        store.setErrors(res.errors ?? [])
        store.setPageErrors(res.page_errors ?? [])
        if (!res.ok) return false
        for (const t of targets) {
          const v = res.items?.[t]
          if (v !== undefined) store.setValue(t, v, depth + 1)
        }
      } else {
        const v = source === 'js' ? str(evalExpr(str(s.value), store.getValues())) : str(s.value)
        targets.forEach((t) => store.setValue(t, v, depth + 1))
      }
      break
    }
    case 'refresh': await Promise.all(list(s.regions).map((r) => store.refreshRegion(r))); break
    case 'submit': return (await store.submit(str(s.button)))?.ok === true // failed or blocked: stop
    case 'server_process': {
      const res = await runProcess(store.ws, store.app, store.pageNo, str(s.process), pick(store.getValues(), list(s.items_to_submit)))
      await applyResult(store, res)
      if (!res.ok) return false
      break
    }
    case 'open_modal': await store.openTarget(resolveNav(s.target as Nav | undefined, store.getValues())); break
    case 'confirm': return store.confirm(str(s.message))
    case 'notify': store.notify(str(s.message), s.color ? str(s.color) : undefined); break
    case 'js': {
      await new Function('values', 'api', str(s.code))(store.getValues(), jsApi(store, depth))
      break
    }
    default: console.warn(`Unknown dynamic action: ${a.action}`)
  }
  return true
}

/**
 * Subscribes the page's dynamic actions to the store's events and fires the `load` ones.
 * Returns an unbind function; actions still pending at that point stop at their next step.
 */
export function bindDynamicActions(page: ClientPage, store: PageActions): () => void {
  const das = [...page.dynamic_actions].sort((a, b) => a.seq - b.seq)
  let alive = true

  async function runDA(da: ClientDA, depth: number): Promise<boolean> {
    const branch = conditionHolds(da.client_condition, store.getValues()) ? 'true' : 'false'
    const actions = da.actions.filter((a) => (a.branch || 'true') === branch).sort((a, b) => a.seq - b.seq)
    for (const a of actions) {
      if (!alive) return true
      try {
        if (!(await runAction(a, store, depth))) return false
      } catch (e) {
        console.error('Dynamic action failed', e)
        store.notify(e instanceof Error ? e.message : String(e), 'red')
        return false
      }
    }
    return true
  }

  const off = store.events.subscribe(async (ev) => {
    if (!alive) return
    if (ev.type === 'change' && ev.depth >= MAX_DEPTH) return
    const depth = ev.type === 'change' ? ev.depth : 0
    let ok = true
    for (const da of das) {
      if (matches(da, ev) && !(await runDA(da, depth))) ok = false
    }
    return ok
  })
  // Deferred so a StrictMode mount/unmount/mount fires load once.
  void Promise.resolve().then(() => alive && store.events.emit({ type: 'load' }))
  return () => { alive = false; off() }
}
