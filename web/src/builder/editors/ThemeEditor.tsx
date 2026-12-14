import {
  Alert, Autocomplete, Box, Button, ColorInput, Grid, Group, Loader, NumberInput, Paper, SegmentedControl, Select, Stack, Switch, Text, TextInput, Title,
} from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import type { CSSProperties, ReactNode } from 'react'
import type { ThemeSpec } from '../../api/types'
import type { RegionProps } from '../../render/registry'
import { footerText, normalizeHex, shades } from '../../theme/theme'
import { builderApi } from '../api'
import { SaveDialogs } from '../designer/SaveBar'
import type { BuilderApp, NavEntry } from '../types'
import { useAppDoc } from './appDoc'

export interface ThemeDraft { name: string; theme: ThemeSpec }

const pickTheme = (app: BuilderApp): ThemeDraft => ({ name: app.name ?? '', theme: app.theme ?? {} })

/** Mantine's named palettes: the primary color picker offers them as swatches (as hex). */
const SWATCHES = ['#228be6', '#15aabf', '#12b886', '#40c057', '#82c91e', '#fab005', '#fd7e14', '#fa5252', '#e64980', '#be4bdb', '#7950f2', '#4c6ef5', '#868e96', '#212529']
const FONTS = [
  'system-ui, sans-serif', 'Inter, sans-serif', 'Roboto, sans-serif', '"Segoe UI", Tahoma, sans-serif',
  'Georgia, serif', '"Courier New", monospace',
]
const IMAGE = /\.(png|jpe?g|gif|svg|webp|ico)$/i

/** Drops empty values so app.yaml only carries what was set. */
export function compactTheme(t: ThemeSpec): ThemeSpec {
  const clean = <T extends object>(o: T | undefined): T | undefined => {
    if (!o) return undefined
    const out = Object.fromEntries(Object.entries(o).filter(([, v]) => v !== '' && v !== undefined && v !== false && v !== 0)) as T
    return Object.keys(out).length ? out : undefined
  }
  const { header, nav, footer, ...top } = t
  return { ...clean(top), header: clean(header), nav: clean(nav), footer: clean(footer) }
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Stack gap="xs">
      <Title order={5}>{title}</Title>
      {children}
    </Stack>
  )
}

/** The app's name, colors, header, menu and footer, with a live preview. */
export default function ThemeEditor({ region }: RegionProps) {
  const doc = useAppDoc(pickTheme, (d, hash) => builderApi.saveTheme(d.name.trim(), compactTheme(d.theme), hash), 'Theme')
  const files = useQuery({ queryKey: ['builder', 'static', 'app'], queryFn: () => builderApi.staticFiles('app'), retry: false, refetchOnWindowFocus: false })
  const d = doc.draft
  if (doc.app.isError) return <Alert color="red">{doc.app.error.message}</Alert>
  if (!d) return <Loader size="sm" />
  const t = d.theme
  const set = (p: Partial<ThemeSpec>) => doc.setDraft({ ...d, theme: { ...t, ...p } })
  const setHeader = (p: NonNullable<ThemeSpec['header']>) => set({ header: { ...t.header, ...p } })
  const setNav = (p: NonNullable<ThemeSpec['nav']>) => set({ nav: { ...t.nav, ...p } })
  const setFooter = (p: NonNullable<ThemeSpec['footer']>) => set({ footer: { ...t.footer, ...p } })
  const logos = (files.data?.files ?? []).filter((f) => IMAGE.test(f.path)).map((f) => `#APP_FILES#${f.path}`)
  const layout = t.nav?.layout || 'side'
  const nameMissing = d.name.trim() === ''

  return (
    <Paper withBorder p="md">
      <Group justify="space-between" mb="xs">
        <Title order={4}>{region.title || 'Theme'}</Title>
        <Button disabled={!doc.dirty || nameMissing} loading={doc.saving} onClick={() => { void doc.save(d) }}>Save</Button>
      </Group>
      <SaveDialogs stale={doc.stale} error={doc.error} onReload={() => { void doc.reload() }} onCancel={doc.dismissStale} onDismissError={doc.dismissError} />
      <Grid gutter="xl">
        <Grid.Col span={{ base: 12, md: 5 }}>
          <Stack gap="lg">
            <Section title="Application">
              <TextInput
                label="Application name" required value={d.name} error={nameMissing ? 'Required' : undefined}
                onChange={(e) => doc.setDraft({ ...d, name: e.currentTarget.value })}
              />
              <PrimaryColor value={t.primary_color ?? ''} onChange={(v) => set({ primary_color: v })} />
              <Box>
                <Text size="sm" fw={500}>Color scheme</Text>
                <SegmentedControl
                  aria-label="Color scheme" value={t.color_scheme || 'light'} onChange={(v) => set({ color_scheme: v as ThemeSpec['color_scheme'] })}
                  data={[{ value: 'light', label: 'Light' }, { value: 'dark', label: 'Dark' }, { value: 'auto', label: 'Follow device' }]}
                />
              </Box>
              <Box>
                <Text size="sm" fw={500}>Corner radius</Text>
                <SegmentedControl
                  aria-label="Corner radius" value={t.radius || 'sm'} onChange={(v) => set({ radius: v as ThemeSpec['radius'] })}
                  data={['xs', 'sm', 'md', 'lg', 'xl']}
                />
              </Box>
              <Autocomplete label="Font" placeholder="Default" data={FONTS} value={t.font_family ?? ''} onChange={(v) => set({ font_family: v })} />
            </Section>
            <Section title="Header">
              <Autocomplete
                label="Logo" placeholder="#APP_FILES#img/logo.png or https://…" data={logos}
                description="An image from Static files, or an https:// URL"
                value={t.header?.logo ?? ''} onChange={(v) => setHeader({ logo: v })}
              />
              <Switch label="Hide the application name" checked={!!t.header?.hide_name} onChange={(e) => setHeader({ hide_name: e.currentTarget.checked })} />
              <Group grow>
                <ColorInput label="Header background" placeholder="Default" value={t.header?.background ?? ''} onChange={(v) => setHeader({ background: v })} />
                <ColorInput label="Header text" placeholder="Default" value={t.header?.color ?? ''} onChange={(v) => setHeader({ color: v })} />
              </Group>
            </Section>
            <Section title="Menu">
              <SegmentedControl
                aria-label="Menu position" value={layout} onChange={(v) => setNav({ layout: v as 'side' | 'top' | 'none' })}
                data={[{ value: 'side', label: 'Side' }, { value: 'top', label: 'Top' }, { value: 'none', label: 'No menu' }]}
              />
              {layout === 'side' && (
                <NumberInput
                  label="Menu width (px)" placeholder="240" min={160} max={400} step={10} clampBehavior="blur"
                  value={t.nav?.width || ''} onChange={(v) => setNav({ width: typeof v === 'number' ? v : 0 })}
                />
              )}
              {layout === 'side' && (
                <Group grow>
                  <ColorInput label="Menu background" placeholder="Default" value={t.nav?.background ?? ''} onChange={(v) => setNav({ background: v })} />
                  <ColorInput label="Menu text" placeholder="Default" value={t.nav?.color ?? ''} onChange={(v) => setNav({ color: v })} />
                </Group>
              )}
              {layout !== 'none' && (
                <Switch
                  label="Show menu icons" description="Set icons on the Navigation page: an icon CSS class or an image"
                  checked={!!t.nav?.show_icons} onChange={(e) => setNav({ show_icons: e.currentTarget.checked })}
                />
              )}
            </Section>
            <Section title="Footer">
              <TextInput
                label="Footer text" placeholder="No footer" description="{year} shows the current year"
                value={t.footer?.text ?? ''} onChange={(e) => setFooter({ text: e.currentTarget.value })}
              />
              <Group grow>
                <ColorInput label="Footer background" placeholder="Default" value={t.footer?.background ?? ''} onChange={(v) => setFooter({ background: v })} />
                <ColorInput label="Footer text color" placeholder="Default" value={t.footer?.color ?? ''} onChange={(v) => setFooter({ color: v })} />
              </Group>
            </Section>
          </Stack>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 7 }}>
          <Box pos="sticky" top={70}>
            <Text size="sm" fw={500} mb={4}>Preview</Text>
            <ThemePreview name={d.name} theme={t} nav={doc.app.data?.nav ?? []} appBase={files.data?.base ?? ''} />
          </Box>
        </Grid.Col>
      </Grid>
    </Paper>
  )
}

const CUSTOM = 'custom'

/** A named Mantine palette, or a custom hex color (a ColorInput alone would wipe a name on blur: it only keeps valid CSS colors). */
function PrimaryColor({ value, onChange }: { value: string; onChange(v: string): void }) {
  const named = value in NAMED
  const custom = !named && value !== ''
  const data = [
    { value: '', label: 'Default (blue)' },
    ...Object.keys(NAMED).map((n) => ({ value: n, label: n[0].toUpperCase() + n.slice(1) })),
    { value: CUSTOM, label: 'Custom color…' },
  ]
  return (
    <Group grow align="flex-start">
      <Select
        label="Primary color" data={data} allowDeselect={false} value={custom ? CUSTOM : value}
        onChange={(v) => onChange(v === CUSTOM ? (normalizeHex(value) ? value : NAMED[value] ?? NAMED.blue) : v ?? '')}
      />
      {custom && <ColorInput label="Custom color" aria-label="Custom primary color" value={value} swatches={SWATCHES} onChange={(v) => { if (v) onChange(v) }} />}
    </Group>
  )
}

const RADIUS: Record<string, number> = { xs: 2, sm: 4, md: 8, lg: 16, xl: 32 }

/** A small mock of the app shell in the draft theme (plain elements: the builder itself keeps its own theme). */
export function ThemePreview({ name, theme: t, nav, appBase }: { name: string; theme: ThemeSpec; nav: NavEntry[]; appBase: string }) {
  const dark = t.color_scheme === 'dark'
  const primary = normalizeHex(t.primary_color) ? shades(t.primary_color!)[6] : namedColor(t.primary_color)
  const radius = RADIUS[t.radius || 'sm']
  const font = t.font_family || 'inherit'
  const layout = t.nav?.layout || 'side'
  const bodyBg = dark ? '#242424' : '#ffffff'
  const text = dark ? '#c9c9c9' : '#000000'
  const border = dark ? '#424242' : '#dee2e6'
  const labels = nav.length ? nav.map((e) => e.label) : ['Home', 'Orders', 'Reports']
  const logo = t.header?.logo ? t.header.logo.replace(/^#APP_FILES#/i, appBase) : ''
  const box = (s: CSSProperties): CSSProperties => ({ boxSizing: 'border-box', ...s })
  return (
    <div data-testid="theme-preview" style={box({ border: `1px solid ${border}`, borderRadius: 8, overflow: 'hidden', fontFamily: font, background: bodyBg, color: text, height: 380, display: 'flex', flexDirection: 'column' })}>
      <div data-testid="preview-header" style={box({ height: 44, display: 'flex', alignItems: 'center', gap: 10, padding: '0 12px', borderBottom: `1px solid ${border}`, background: t.header?.background || bodyBg, color: t.header?.color || text })}>
        {logo && <img src={logo} alt="" style={{ height: 24 }} />}
        {!t.header?.hide_name && <strong>{name || 'Application'}</strong>}
        {layout === 'top' && (
          <div style={{ display: 'flex', gap: 4, marginLeft: 16 }}>
            {labels.slice(0, 5).map((l, i) => (
              <span key={l + i} style={{ padding: '4px 8px', borderRadius: radius, background: i === 0 ? `${primary}22` : undefined, color: i === 0 ? primary : 'inherit', fontSize: 13 }}>{l}</span>
            ))}
          </div>
        )}
        <span style={{ marginLeft: 'auto', fontSize: 12, opacity: 0.8 }}>user · Log out</span>
      </div>
      <div style={{ display: 'flex', flex: 1, minHeight: 0 }}>
        {layout === 'side' && (
          <div data-testid="preview-nav" style={box({ width: Math.round((t.nav?.width || 240) / 2), padding: 6, borderRight: `1px solid ${border}`, background: t.nav?.background || bodyBg, color: t.nav?.color || text, fontSize: 13 })}>
            {labels.slice(0, 6).map((l, i) => (
              <div key={l + i} style={{ padding: '6px 8px', borderRadius: radius, background: i === 0 ? `${primary}22` : undefined, color: i === 0 ? primary : 'inherit' }}>{l}</div>
            ))}
          </div>
        )}
        <div style={{ flex: 1, padding: 16 }}>
          <div style={{ fontSize: 18, fontWeight: 700, marginBottom: 8 }}>Page title</div>
          <div style={{ border: `1px solid ${border}`, borderRadius: radius, padding: 12, marginBottom: 12, fontSize: 13 }}>
            A region with some content. <span style={{ color: primary, textDecoration: 'underline' }}>A link</span>
          </div>
          <span data-testid="preview-button" style={{ display: 'inline-block', background: primary, color: '#fff', padding: '6px 14px', borderRadius: radius, fontSize: 13 }}>Save</span>
        </div>
      </div>
      {t.footer?.text && (
        <div data-testid="preview-footer" style={box({ height: 30, display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 12, borderTop: `1px solid ${border}`, background: t.footer.background || bodyBg, color: t.footer.color || text })}>
          {footerText(t.footer.text)}
        </div>
      )}
    </div>
  )
}

const NAMED: Record<string, string> = {
  dark: '#2e2e2e', gray: '#868e96', red: '#fa5252', pink: '#e64980', grape: '#be4bdb', violet: '#7950f2', indigo: '#4c6ef5',
  blue: '#228be6', cyan: '#15aabf', teal: '#12b886', green: '#40c057', lime: '#82c91e', yellow: '#fab005', orange: '#fd7e14',
}
const namedColor = (c?: string): string => NAMED[c ?? ''] ?? NAMED.blue
