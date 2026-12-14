import { AppShell as MAppShell, Alert, Burger, Button, Center, Group, Image, Loader, Text, Title } from '@mantine/core'
import { useDisclosure, useLocalStorage } from '@mantine/hooks'
import { useQuery } from '@tanstack/react-query'
import { useEffect, type CSSProperties } from 'react'
import { Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { getAppTheme, getMe, getNav, logout } from '../api/client'
import type { ThemeSpec } from '../api/types'
import { footerText } from '../theme/theme'
import { useAppTheme } from '../theme/ThemeHost'
import { AppAssetsGate } from './AppAssetsGate'
import { confirmLeave } from './leaveGuard'
import { Nav, TopNav } from './Nav'

const NO_THEME: ThemeSpec = {}

/** Inline colors for a shell part; unset colors keep Mantine's. */
const paint = (background?: string, color?: string): CSSProperties => ({
  ...(background ? { background } : {}),
  ...(color ? { color } : {}),
})

export function AppShell() {
  const { ws = '', app = '' } = useParams()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const me = useQuery({ queryKey: ['me', ws], queryFn: () => getMe(ws), retry: false })
  const nav = useQuery({ queryKey: ['nav', ws, app], queryFn: () => getNav(ws, app), retry: false })
  const look = useQuery({ queryKey: ['theme', ws, app], queryFn: () => getAppTheme(ws, app), retry: false, refetchOnWindowFocus: false })
  const theme: ThemeSpec = look.data?.theme ?? NO_THEME
  useAppTheme(look.data?.theme)
  // Desktop: the menu shows until hidden, and stays as left across reloads. Mobile: it opens over the page on demand.
  const [desktopOpen, setDesktopOpen] = useLocalStorage({ key: 'apx.nav.open', defaultValue: true })
  const [mobileOpen, mobile] = useDisclosure(false)

  const name = typeof look.data?.name === 'string' ? look.data.name : ''
  useEffect(() => {
    if (!name) return
    const before = document.title
    document.title = name
    return () => { document.title = before }
  }, [name])

  async function onLogout() {
    if (!(await confirmLeave())) return
    await logout(ws).catch(() => undefined)
    // The login page clears the query cache once this shell is gone, so the next user sees nothing of ours.
    navigate(`/w/${ws}/login`, { replace: true })
  }

  const header = theme.header ?? {}
  const navT = theme.nav ?? {}
  const layout = navT.layout || 'side'
  const footer = theme.footer?.text ? theme.footer : undefined
  const showIcons = !!navT.show_icons
  const navTree = nav.data && Array.isArray(nav.data) ? nav.data : undefined
  // Top layout: the menu sits in the header on desktop, and in a drawer-like navbar on mobile.
  const navbar = layout === 'none' ? undefined : {
    width: navT.width || 240, breakpoint: 'sm',
    collapsed: { desktop: layout === 'top' || !desktopOpen, mobile: !mobileOpen },
  }

  // Hold the shell until the theme is known, so a dark or colored app does not first paint in the default look.
  if (look.isPending) return <Center h="100vh"><Loader size="sm" /></Center>

  return (
    <MAppShell header={{ height: 56 }} navbar={navbar} footer={footer ? { height: 36 } : undefined} padding="md">
      <MAppShell.Header style={paint(header.background, header.color)} data-testid="app-header">
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap">
            {layout !== 'none' && (
              <Burger opened={mobileOpen} onClick={mobile.toggle} hiddenFrom="sm" size="sm" color={header.color} aria-label="Toggle menu" data-testid="nav-toggle-mobile" />
            )}
            {layout === 'side' && (
              <Burger
                opened={desktopOpen} onClick={() => setDesktopOpen((o) => !o)} visibleFrom="sm" size="sm" color={header.color}
                aria-label={desktopOpen ? 'Hide menu' : 'Show menu'} data-testid="nav-toggle"
              />
            )}
            {header.logo && <Image src={header.logo} alt={name || 'Logo'} h={32} w="auto" fit="contain" data-testid="app-logo" />}
            {!header.hide_name && <Title order={4} c={header.color ? 'inherit' : undefined} data-testid="app-name">{name || 'APX'}</Title>}
          </Group>
          {layout === 'top' && navTree && (
            <Group visibleFrom="sm" style={{ flex: 1, minWidth: 0 }} px="md" data-testid="top-nav">
              <TopNav ws={ws} app={app} entries={navTree} activePath={pathname} showIcons={showIcons} color={header.color} />
            </Group>
          )}
          <Group wrap="nowrap">
            {me.data && <span>{me.data.username}</span>}
            <Button variant="subtle" size="xs" c={header.color ? 'inherit' : undefined} onClick={onLogout}>Log out</Button>
          </Group>
        </Group>
      </MAppShell.Header>
      {navbar && (
        <MAppShell.Navbar p="xs" style={layout === 'side' ? paint(navT.background, navT.color) : undefined} data-testid="app-navbar">
          {nav.isPending && <Loader size="sm" m="sm" />}
          {nav.error && <Alert color="red">{nav.error.message}</Alert>}
          {navTree && <Nav ws={ws} app={app} entries={navTree} activePath={pathname} showIcons={showIcons} />}
        </MAppShell.Navbar>
      )}
      <MAppShell.Main><AppAssetsGate ws={ws} app={app}><Outlet /></AppAssetsGate></MAppShell.Main>
      {footer && (
        <MAppShell.Footer style={paint(footer.background, footer.color)} data-testid="app-footer">
          <Group h="100%" px="md" justify="center"><Text size="sm" c="inherit">{footerText(footer.text ?? '')}</Text></Group>
        </MAppShell.Footer>
      )}
    </MAppShell>
  )
}
