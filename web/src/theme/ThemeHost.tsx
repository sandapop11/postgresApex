import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { MantineProvider } from '@mantine/core'
import type { ThemeSpec } from '../api/types'
import { mantineTheme } from './theme'

const SetTheme = createContext<(t: ThemeSpec | undefined) => void>(() => {})

function prefersDark(): boolean {
  return typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches
}

/** The light/dark scheme to force: auto follows the OS setting, live. */
function useScheme(pref: ThemeSpec['color_scheme']): 'light' | 'dark' {
  const [dark, setDark] = useState(prefersDark)
  useEffect(() => {
    if (pref !== 'auto' || typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const on = () => setDark(mq.matches)
    on()
    mq.addEventListener?.('change', on)
    return () => mq.removeEventListener?.('change', on)
  }, [pref])
  if (pref === 'dark') return 'dark'
  if (pref === 'auto') return dark ? 'dark' : 'light'
  return 'light'
}

/** Owns the MantineProvider; the app shell pushes its app's theme with useAppTheme (others get the default look). */
export function ThemeHost({ children }: { children: ReactNode }) {
  const [spec, setSpec] = useState<ThemeSpec | undefined>()
  const theme = useMemo(() => mantineTheme(spec), [spec])
  const scheme = useScheme(spec?.color_scheme)
  return (
    <MantineProvider theme={theme} forceColorScheme={scheme}>
      <SetTheme.Provider value={setSpec}>{children}</SetTheme.Provider>
    </MantineProvider>
  )
}

/** Applies an app theme while the caller is mounted. */
export function useAppTheme(spec: ThemeSpec | undefined): void {
  const set = useContext(SetTheme)
  const key = spec ? JSON.stringify(spec) : ''
  useEffect(() => {
    set(key ? (JSON.parse(key) as ThemeSpec) : undefined)
    return () => set(undefined)
  }, [set, key])
}
