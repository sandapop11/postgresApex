import { Button, Image, Menu, NavLink } from '@mantine/core'
import { Link, useNavigate } from 'react-router-dom'
import type { Nav as NavTarget, NavEntry } from '../api/types'
import { isPrintUrl, printUrl } from '../render/print'
import { isImageIcon, resolveFileTokens } from '../theme/theme'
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

/** A nav entry's icon: an image (file token, path or URL) or CSS classes on an <i> (e.g. an icon font loaded by app CSS). */
export function NavIcon({ icon }: { icon?: string }) {
  if (!icon) return null
  if (isImageIcon(icon)) return <Image src={resolveFileTokens(icon)} alt="" w={18} h={18} fit="contain" data-testid="nav-icon" />
  return <i className={icon} aria-hidden="true" data-testid="nav-icon" />
}

type EntryProps = { e: NavEntry; ws: string; app: string; active: string; showIcons: boolean }

function Entry({ e, ws, app, active, showIcons }: EntryProps) {
  const navigate = useNavigate()
  const href = targetHref(ws, app, e.target)
  const kids = e.children?.map((c) => <Entry key={c.static_id} e={c} ws={ws} app={app} active={active} showIcons={showIcons} />)
  const common = { label: e.label, defaultOpened: true, childrenOffset: 16, leftSection: showIcons && e.icon ? <NavIcon icon={e.icon} /> : undefined }
  if (href === undefined) return <NavLink {...common}>{kids}</NavLink>
  if (e.target?.url !== undefined) return <NavLink {...common} component="a" href={href}>{kids}</NavLink>
  return (
    <NavLink {...common} component={Link} to={href} active={active === href.split('?')[0]} onClick={guardLinkClick(navigate, href)}>
      {kids}
    </NavLink>
  )
}

type NavProps = { ws: string; app: string; entries: NavEntry[]; activePath: string; showIcons?: boolean }

export function Nav({ ws, app, entries, activePath, showIcons = false }: NavProps) {
  return <>{entries.map((e) => <Entry key={e.static_id} e={e} ws={ws} app={app} active={activePath} showIcons={showIcons} />)}</>
}

/** Flattens an entry's descendants for a one-level dropdown. */
function descendants(e: NavEntry): NavEntry[] {
  return (e.children ?? []).flatMap((c) => [c, ...descendants(c)])
}

function TopItem({ e, ws, app, active, showIcons, color }: EntryProps & { color?: string }) {
  const navigate = useNavigate()
  const icon = (n: NavEntry) => (showIcons && n.icon ? <NavIcon icon={n.icon} /> : undefined)
  const isActive = (n: NavEntry) => { const h = targetHref(ws, app, n.target); return h !== undefined && active === h.split('?')[0] }
  const style = color ? { color } : undefined
  const kids = descendants(e)
  if (kids.length === 0) {
    const href = targetHref(ws, app, e.target)
    const p = { variant: isActive(e) ? 'light' : 'subtle', size: 'sm', leftSection: icon(e), style } as const
    if (href === undefined) return <Button {...p}>{e.label}</Button>
    if (e.target?.url !== undefined) return <Button {...p} component="a" href={href}>{e.label}</Button>
    return <Button {...p} component={Link} to={href} onClick={guardLinkClick(navigate, href)}>{e.label}</Button>
  }
  const item = (n: NavEntry, label = n.label) => {
    const href = targetHref(ws, app, n.target)
    const p = { leftSection: icon(n) }
    if (href === undefined) return <Menu.Item key={n.static_id} {...p} disabled>{label}</Menu.Item>
    if (n.target?.url !== undefined) return <Menu.Item key={n.static_id} {...p} component="a" href={href}>{label}</Menu.Item>
    return <Menu.Item key={n.static_id} {...p} component={Link} to={href} onClick={guardLinkClick(navigate, href)}>{label}</Menu.Item>
  }
  return (
    <Menu trigger="click-hover" position="bottom-start" withinPortal>
      <Menu.Target>
        <Button variant={kids.some(isActive) ? 'light' : 'subtle'} size="sm" leftSection={icon(e)} style={style}>{e.label} ▾</Button>
      </Menu.Target>
      <Menu.Dropdown>
        {targetHref(ws, app, e.target) !== undefined && item(e)}
        {kids.map((c) => item(c))}
      </Menu.Dropdown>
    </Menu>
  )
}

/** The menu as a row of buttons in the header; entries with children open a dropdown. */
export function TopNav({ ws, app, entries, activePath, showIcons = false, color }: NavProps & { color?: string }) {
  return <>{entries.map((e) => <TopItem key={e.static_id} e={e} ws={ws} app={app} active={activePath} showIcons={showIcons} color={color} />)}</>
}
