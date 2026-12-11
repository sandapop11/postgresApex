import { NavLink } from '@mantine/core'
import { Link, useNavigate } from 'react-router-dom'
import type { Nav as NavTarget, NavEntry } from '../api/types'
import { isPrintUrl, printUrl } from '../render/print'
import { guardLinkClick } from './leaveGuard'

/** Router path (with item params) for a navigation target; undefined for none. */
export function targetHref(ws: string, app: string, t?: NavTarget): string | undefined {
  if (!t) return undefined
  if (isPrintUrl(t.url)) return printUrl(ws, app, t.url, {}).href
  if (t.url) return t.url
  if (!t.page) return undefined
  const qs = new URLSearchParams(t.items ?? {})
  if (t.clear_cache) qs.set('clear', '1')
  const q = qs.toString()
  return `/w/${ws}/app/${app}/page/${t.page}${q ? `?${q}` : ''}`
}

function Entry({ e, ws, app, active }: { e: NavEntry; ws: string; app: string; active: string }) {
  const navigate = useNavigate()
  const href = targetHref(ws, app, e.target)
  const kids = e.children?.map((c) => <Entry key={c.static_id} e={c} ws={ws} app={app} active={active} />)
  const common = { label: e.label, defaultOpened: true, childrenOffset: 16 }
  if (href === undefined) return <NavLink {...common}>{kids}</NavLink>
  if (e.target?.url !== undefined) return <NavLink {...common} component="a" href={href}>{kids}</NavLink>
  return (
    <NavLink {...common} component={Link} to={href} active={active === href.split('?')[0]} onClick={guardLinkClick(navigate, href)}>
      {kids}
    </NavLink>
  )
}

export function Nav({ ws, app, entries, activePath }: { ws: string; app: string; entries: NavEntry[]; activePath: string }) {
  return <>{entries.map((e) => <Entry key={e.static_id} e={e} ws={ws} app={app} active={activePath} />)}</>
}
