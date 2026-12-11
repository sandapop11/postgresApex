import { s, type Field } from './fields'

// Settings of each dynamic action type, as web/src/da/engine.ts (runAction) reads them. daActions.test.ts checks that
// every action the engine handles has an entry here and that every settings key it reads is offered.
const items = s('items', 'Items', 'items')
const regions = s('regions', 'Regions', 'regions')
const buttons = s('buttons', 'Buttons', 'buttons')
const targets = [items, regions, buttons]
const process = s('process', 'Process (ajax)', 'process')
const itemsToSubmit = s('items_to_submit', 'Items to submit', 'items')
const message = s('message', 'Message', 'text')

export const daActionSchemas: Record<string, Field[]> = {
  show: targets,
  hide: targets,
  enable: targets,
  disable: targets,
  clear: [items],
  set_value: [
    s('items', 'Items to set', 'items'),
    s('source', 'Source', 'select', { options: ['static', 'js', 'process'] }),
    s('value', 'Value (text, or a JS expression over `values` for source js)', 'textarea'),
    process,
    itemsToSubmit,
  ],
  refresh: [regions],
  submit: [s('button', 'Button', 'button')],
  server_process: [process, itemsToSubmit],
  open_modal: [s('target', 'Target', 'nav')],
  confirm: [message],
  notify: [message, s('color', 'Color', 'text')],
  js: [s('code', 'Code (`values` and `api` in scope)', 'textarea')],
}

export const daActionNames = Object.keys(daActionSchemas)

/** The fields to show for an action with these settings (set_value: value for static/js, process fields for process). */
export function daActionFields(action: string, settings: Record<string, unknown>): Field[] {
  const fields = daActionSchemas[action] ?? []
  if (action !== 'set_value') return fields
  const fromProcess = settings.source === 'process'
  return fields.filter((f) => (f.key === 'value' ? !fromProcess : f.key === 'process' || f.key === 'items_to_submit' ? fromProcess : true))
}
