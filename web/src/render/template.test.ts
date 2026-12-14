import { describe, expect, it } from 'vitest'
import { substitute } from './template'

describe('substitute', () => {
  it('escapes item values by default', () => {
    expect(substitute('Hi &P1_NAME.', { P1_NAME: '<b>' })).toBe('Hi &lt;b&gt;')
  })
  it('keeps raw when escape=false', () => {
    expect(substitute('Hi &P1_NAME.', { P1_NAME: '<b>' }, undefined, false)).toBe('Hi <b>')
  })
  it('is case-insensitive and blanks unknown items', () => {
    expect(substitute('&p1_name.|&NOPE.', { P1_NAME: 'x' })).toBe('x|')
  })
  it('substitutes #COL# from the row', () => {
    expect(substitute('<a>#id#</a> #NAME#', {}, { ID: 5, name: 'A&B' })).toBe('<a>5</a> A&amp;B')
  })
  it('leaves unknown columns and null values empty', () => {
    expect(substitute('[#X#][#N#]', {}, { N: null })).toBe('[#X#][]')
  })
})

describe('file tokens', () => {
  it('replaces #app_files# and #WORKSPACE_FILES# unescaped before column lookup', async () => {
    const { setFileBases } = await import('./assets')
    setFileBases({ app: '/static/w/a/app/1/vabc/', workspace: '/static/w/a/files/vdef/' })
    expect(substitute('<img src="#app_files#a.png">', {})).toBe('<img src="/static/w/a/app/1/vabc/a.png">')
    expect(substitute('#WORKSPACE_FILES#x.css', {}, { APP_FILES: 'no' })).toBe('/static/w/a/files/vdef/x.css')
  })
})
