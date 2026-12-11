import { Route, Routes } from 'react-router-dom'
import { ModalHost } from './render/ModalHost'
import { PageView } from './render/PageView'
import { AppShell } from './shell/AppShell'
import { AppHome, WorkspaceHome } from './shell/Home'
import { LeaveGuardTracker } from './shell/leaveGuard'
import { Login } from './shell/Login'

/** The route tree, inside the modal host; shared by main.tsx and the app-tree test. */
export function AppRoutes() {
  return (
    <ModalHost>
      <LeaveGuardTracker />
      <Routes>
        <Route path="/w/:ws" element={<WorkspaceHome />} />
        <Route path="/w/:ws/login" element={<Login />} />
        <Route path="/w/:ws/app/:app" element={<AppShell />}>
          <Route index element={<AppHome />} />
          <Route path="page/:page" element={<PageView />} />
        </Route>
        <Route path="*" element={<p style={{ padding: 16 }}>Open /w/&lt;workspace&gt;/login</p>} />
      </Routes>
    </ModalHost>
  )
}
