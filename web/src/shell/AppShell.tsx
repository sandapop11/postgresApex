import { AppShell as MAppShell, Alert, Button, Group, Loader, Title } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import { Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { getMe, getNav, logout } from '../api/client'
import { confirmLeave } from './leaveGuard'
import { Nav } from './Nav'

export function AppShell() {
  const { ws = '', app = '' } = useParams()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const me = useQuery({ queryKey: ['me', ws], queryFn: () => getMe(ws), retry: false })
  const nav = useQuery({ queryKey: ['nav', ws, app], queryFn: () => getNav(ws, app), retry: false })

  async function onLogout() {
    if (!(await confirmLeave())) return
    await logout(ws).catch(() => undefined)
    // The login page clears the query cache once this shell is gone, so the next user sees nothing of ours.
    navigate(`/w/${ws}/login`, { replace: true })
  }

  return (
    <MAppShell header={{ height: 56 }} navbar={{ width: 240, breakpoint: 'sm' }} padding="md">
      <MAppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Title order={4}>APX</Title>
          <Group>
            {me.data && <span>{me.data.username}</span>}
            <Button variant="subtle" size="xs" onClick={onLogout}>Log out</Button>
          </Group>
        </Group>
      </MAppShell.Header>
      <MAppShell.Navbar p="xs">
        {nav.isPending && <Loader size="sm" m="sm" />}
        {nav.error && <Alert color="red">{nav.error.message}</Alert>}
        {nav.data && <Nav ws={ws} app={app} entries={nav.data} activePath={pathname} />}
      </MAppShell.Navbar>
      <MAppShell.Main><Outlet /></MAppShell.Main>
    </MAppShell>
  )
}
