import { Alert, Anchor, Loader, Paper, Stack, Text, Title } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import { Link, Navigate, useParams } from 'react-router-dom'
import { getMe } from '../api/client'
import type { AppSummary } from '../api/types'

export const appHomePath = (ws: string, a: AppSummary) => `/w/${ws}/app/${a.id}/page/${a.home_page || 1}`

/** Where to go after login without `next`: the home page of the only app, else the workspace's app list. */
export function landingPath(ws: string, apps: AppSummary[] | undefined): string {
  return apps?.length === 1 ? appHomePath(ws, apps[0]) : `/w/${ws}`
}

const useMe = (ws: string) => useQuery({ queryKey: ['me', ws], queryFn: () => getMe(ws), retry: false })

/** Index route /w/:ws/app/:app: redirects to the app's home page (from /me). */
export function AppHome() {
  const { ws = '', app = '' } = useParams()
  const me = useMe(ws)
  if (me.isPending) return <Loader m="md" />
  if (me.error) return <Alert color="red">{me.error.message}</Alert>
  const a = me.data.apps?.find((x) => String(x.id) === app)
  if (!a) return <Alert color="red" title="Application not available">Application {app} does not exist or you may not open it.</Alert>
  return <Navigate to={appHomePath(ws, a)} replace />
}

/** /w/:ws: the apps this user may open. */
export function WorkspaceHome() {
  const { ws = '' } = useParams()
  const me = useMe(ws)
  if (me.isPending) return <Loader m="md" />
  if (me.error) return <Alert color="red" m="md">{me.error.message}</Alert>
  const apps = me.data.apps ?? []
  return (
    <Paper withBorder p="xl" m="md" maw={480}>
      <Title order={3} mb="md">Applications</Title>
      {apps.length === 0
        ? <Text c="dimmed">No applications are available to you in this workspace.</Text>
        : (
          <Stack gap="xs">
            {apps.map((a) => <Anchor key={a.id} component={Link} to={appHomePath(ws, a)}>{a.name || `App ${a.id}`}</Anchor>)}
          </Stack>
        )}
    </Paper>
  )
}
