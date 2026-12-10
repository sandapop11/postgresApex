import { submitPage as postSubmit } from '../api/client'
import type { FieldError, Nav, SubmitResult } from '../api/types'
import type { PageActions } from '../da/events'
import { substitute } from './template'

/** Page-store functions the submit flow needs on top of PageActions. */
export interface SubmitCtx extends PageActions {
  setSubmitting: (on: boolean) => void
  /** Client-side validators (e.g. JSON-schema forms); a non-empty result blocks the submit. */
  preSubmit: () => FieldError[]
}

/** Substitutes `&ITEM.` references in a button/DA target's item values from the current page values. */
export function resolveNav(nav: Nav | undefined, values: Record<string, string>): Nav | undefined {
  if (!nav?.items) return nav
  const items = Object.fromEntries(Object.entries(nav.items).map(([k, t]) => [k, substitute(t, values, undefined, false)]))
  return { ...nav, items }
}

/**
 * Applies a server result to the page: items, messages, errors; then (only when ok)
 * refresh, redirect and close_dialog. Failures never navigate or close.
 */
export async function applyResult(
  store: Pick<PageActions, 'applyItems' | 'notify' | 'setErrors' | 'setPageErrors' | 'refreshRegion' | 'openTarget' | 'closeDialog'>,
  res: SubmitResult,
): Promise<void> {
  const items = res.items ?? {}
  store.applyItems(items)
  res.messages?.forEach((m) => store.notify(m))
  store.setErrors(res.errors ?? [])
  store.setPageErrors(res.page_errors ?? [])
  if (!res.ok) return
  await Promise.all((res.refresh ?? []).map((r) => store.refreshRegion(r)))
  if (res.redirect) await store.openTarget(res.redirect)
  if (res.close_dialog) store.closeDialog(items)
}

/** Posts all current values with the pressed button and applies the result. */
export async function submitPage(ctx: SubmitCtx, button: string): Promise<SubmitResult | undefined> {
  const pre = ctx.preSubmit()
  if (pre.length > 0) {
    ctx.setErrors(pre)
    ctx.setPageErrors([])
    return undefined
  }
  ctx.setSubmitting(true)
  try {
    const res = await postSubmit(ctx.ws, ctx.app, ctx.pageNo, ctx.getValues(), button)
    await applyResult(ctx, res)
    return res
  } catch (e) {
    // HTTP 400 and similar: shown on the page; 401 is redirected by the client.
    ctx.setErrors([])
    ctx.setPageErrors([e instanceof Error ? e.message : String(e)])
    return undefined
  } finally {
    ctx.setSubmitting(false)
  }
}
