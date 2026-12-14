import { describe, expect, it } from 'vitest'
import { setFileBases } from '../render/assets'
import { footerText, isImageIcon, mantineTheme, normalizeHex, resolveFileTokens, shades } from './theme'

describe('theme helpers', () => {
  it('normalizes hex colors', () => {
    expect(normalizeHex('#ABC')).toBe('#aabbcc')
    expect(normalizeHex('#0b7285')).toBe('#0b7285')
    expect(normalizeHex('teal')).toBeUndefined()
    expect(normalizeHex('#12345')).toBeUndefined()
  })

  it('makes ten shades, lightest first, the color itself at 6', () => {
    const s = shades('#0b7285')
    expect(s).toHaveLength(10)
    expect(s[6]).toBe('#0b7285')
    const lum = (h: string) => parseInt(h.slice(1, 3), 16) + parseInt(h.slice(3, 5), 16) + parseInt(h.slice(5, 7), 16)
    for (let i = 1; i < 10; i++) expect(lum(s[i])).toBeLessThan(lum(s[i - 1]))
  })

  it('maps a hex primary to a brand palette and a name to itself', () => {
    const hex = mantineTheme({ primary_color: '#0b7285', radius: 'lg', font_family: 'Inter' })
    expect(hex.primaryColor).toBe('brand')
    expect(hex.colors?.brand?.[6]).toBe('#0b7285')
    expect(hex.defaultRadius).toBe('lg')
    expect(hex.fontFamily).toBe('Inter')
    expect(mantineTheme({ primary_color: 'teal' }).primaryColor).toBe('teal')
    expect(mantineTheme(undefined).primaryColor).toBeUndefined()
  })

  it('fills {year} in the footer', () => {
    expect(footerText('(c) {year} Acme', new Date(2031, 0, 1))).toBe('(c) 2031 Acme')
  })

  it('tells image icons from CSS class icons and resolves file tokens', () => {
    expect(isImageIcon('#APP_FILES#img/home.svg')).toBe(true)
    expect(isImageIcon('https://x.example/i.png')).toBe(true)
    expect(isImageIcon('fa fa-home')).toBe(false)
    setFileBases({ app: '/static/w/d/app/1/v1/', workspace: '/static/w/d/files/v2/' })
    expect(resolveFileTokens('#app_files#a.png')).toBe('/static/w/d/app/1/v1/a.png')
    expect(resolveFileTokens('#WORKSPACE_FILES#b.png')).toBe('/static/w/d/files/v2/b.png')
  })
})
