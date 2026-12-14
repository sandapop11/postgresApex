import '@mantine/core/styles.css'
import '@mantine/notifications/styles.css'
// @mantine/dates is a peer of @rjsf/mantine: json_form date/time widgets render its components.
import '@mantine/dates/styles.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { MantineProvider } from '@mantine/core'
import { ModalsProvider } from '@mantine/modals'
import { Notifications } from '@mantine/notifications'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter } from 'react-router-dom'
import { AppRoutes } from './AppRoutes'
import { startDevReload } from './devReload'
import { installLeaveGuard } from './shell/leaveGuard'
import { notify } from './render/ui'
import { setAssetErrorHandler } from './render/assets'
import type { Me } from './api/types'
import './regions'
import './items'

const queryClient = new QueryClient()

// Hot reload: in Vite dev builds, or when the server runs `apx dev` (its /me says so), re-render on app changes.
startDevReload(queryClient, {
  immediate: import.meta.env.DEV,
  onError: (msg) => notify(`App import failed: ${msg}`, 'red'),
})

// Failing app/page files or scripts: always console.error'd (assets.ts); also a notification when developing.
let devMode = import.meta.env.DEV
queryClient.getQueryCache().subscribe((ev) => {
  if (ev.type === 'updated' && ev.query.queryKey[0] === 'me' && (ev.query.state.data as Me | undefined)?.dev_events) devMode = true
})
setAssetErrorHandler((msg) => { if (devMode) notify(msg, 'red') })

// Before the router mounts: its Back/Forward listener must run first.
installLeaveGuard()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <MantineProvider>
      <ModalsProvider>
        <Notifications />
        <QueryClientProvider client={queryClient}>
          <BrowserRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }}>
            <AppRoutes />
          </BrowserRouter>
        </QueryClientProvider>
      </ModalsProvider>
    </MantineProvider>
  </StrictMode>,
)
