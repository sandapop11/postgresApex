import { createTheme, type MantineColorsTuple, type MantineThemeOverride } from '@mantine/core'
import type { ThemeSpec } from '../api/types'
import { fileBases } from '../render/assets'

const HEX = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i

/** #abc / #aabbcc as #aabbcc (lowercase); undefined for anything else. */
export function normalizeHex(c: string | undefined): string | undefined {
  if (!c || !HEX.test(c)) return undefined
  const h = c.slice(1).toLowerCase()
  return '#' + (h.length === 3 ? h.split('').map((x) => x + x).join('') : h)
}

function mix(hex: string, target: number, amount: number): string {
  const n = parseInt(hex.slice(1), 16)
  const ch = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => Math.round(v + (target - v) * amount))
  return '#' + ch.map((v) => v.toString(16).padStart(2, '0')).join('')
}

/** Ten shades of a color for a Mantine palette: lighter 0-5, the color itself at 6 (Mantine's primary shade), darker 7-9. */
export function shades(color: string): MantineColorsTuple {
  const base = normalizeHex(color) ?? '#228be6'
  const light = [0.92, 0.8, 0.64, 0.48, 0.32, 0.16].map((a) => mix(base, 255, a))
  const dark = [0.15, 0.3, 0.45].map((a) => mix(base, 0, a))
  return [...light, base, ...dark] as unknown as MantineColorsTuple
}

/** The Mantine theme for an app theme (undefined fields keep Mantine's defaults). */
export function mantineTheme(t: ThemeSpec | undefined): MantineThemeOverride {
  const o: MantineThemeOverride = {}
  const pc = t?.primary_color
  if (pc && normalizeHex(pc)) {
    o.colors = { brand: shades(pc) }
    o.primaryColor = 'brand'
  } else if (pc) {
    o.primaryColor = pc
  }
  if (t?.radius) o.defaultRadius = t.radius
  if (t?.font_family) {
    o.fontFamily = t.font_family
    o.headings = { fontFamily: t.font_family }
  }
  return createTheme(o)
}

/** Footer text with {year} as the current year. */
export const footerText = (text: string, now = new Date()): string => text.replace(/\{year\}/g, String(now.getFullYear()))

/** A nav icon that names an image (a file token, a path or a URL) rather than a CSS class. */
export const isImageIcon = (icon: string): boolean => /^#|\/|^https?:/i.test(icon)

/** Replaces #APP_FILES# / #WORKSPACE_FILES# with the current app's file base URLs. */
export function resolveFileTokens(s: string): string {
  const b = fileBases()
  return s.replace(/#APP_FILES#/gi, b.app).replace(/#WORKSPACE_FILES#/gi, b.workspace)
}
