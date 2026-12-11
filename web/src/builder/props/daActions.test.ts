import { expect, it } from 'vitest'
import engineSource from '../../da/engine.ts?raw'
import { daActionSchemas } from './daActions'

// The body of runAction: the switch over action names and the settings (`s.<key>`) they read.
const runAction = engineSource.slice(engineSource.indexOf('async function runAction'), engineSource.indexOf('export function bindDynamicActions'))
const handled = [...runAction.matchAll(/case '([a-z_]+)'/g)].map((m) => m[1])
const read = new Set([...runAction.matchAll(/\bs\.([a-z_]+)/g)].map((m) => m[1]))
// set_value also accepts `item` for `items` (meta.DAAction docs); the editor writes `items` and keeps `item` as other settings.
const ALIASES = new Set(['item'])

it('every dynamic action the engine handles has a settings schema, and nothing else does', () => {
  expect(handled.length).toBeGreaterThan(10)
  expect(Object.keys(daActionSchemas).sort()).toEqual([...new Set(handled)].sort())
})

it('every settings key the engine reads is offered by some action schema', () => {
  const offered = new Set(Object.values(daActionSchemas).flat().map((f) => f.key))
  expect(read.size).toBeGreaterThan(5)
  for (const k of read) if (!ALIASES.has(k)) expect(offered, `settings.${k}`).toContain(k)
  for (const f of Object.values(daActionSchemas).flat()) expect(f.inSettings, f.key).toBe(true)
})
