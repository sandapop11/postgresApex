import { f, s, type Field } from './fields'

export const pageCommon: Field[] = [
  // Changing it renumbers the page on save (after confirming any references to the old number).
  f('no', 'Page number', 'number'),
  f('title', 'Title', 'text'),
  f('alias', 'Alias', 'text'),
  f('mode', 'Mode', 'select', { options: ['', 'normal', 'modal'] }),
  f('parent_page', 'Parent page', 'page'),
  f('auth_key', 'Auth key', 'authkey'),
  f('css_files', 'CSS files', 'filelist'),
  f('js_files', 'JavaScript files', 'filelist'),
  f('css', 'Inline CSS', 'css'),
  f('js', 'JavaScript: function and global variable declarations', 'js'),
  f('js_onload', 'JavaScript: execute when page loads', 'js'),
]

export const buttonCommon: Field[] = [
  f('static_id', 'Static ID', 'text'),
  f('region_static_id', 'Region', 'text'),
  f('label', 'Label', 'text'),
  f('position', 'Position', 'position'),
  f('action', 'Action', 'select', { options: ['submit', 'redirect', 'da'] }),
  f('target', 'Target', 'nav'),
  f('hot', 'Hot', 'bool'),
  f('condition', 'Condition', 'condition'),
  f('auth_key', 'Auth key', 'authkey'),
]

export const processCommon: Field[] = [
  f('static_id', 'Static ID', 'text'),
  f('point', 'Point', 'select', { options: ['load', 'submit', 'ajax'] }),
  f('type', 'Type', 'select', { options: ['sql', 'form_fetch', 'form_dml', 'close_dialog', 'clear_state'] }),
  f('success_message', 'Success message', 'text'),
  f('error_message', 'Error message', 'text'),
  f('condition', 'Condition', 'condition'),
]

const form = [s('table', 'Table', 'table'), s('pk_column', 'PK column', 'column'), s('pk_item', 'PK item', 'item')]
const scope = s('scope', 'Scope (SQL predicate)', 'text')
export const processByType: Record<string, Field[]> = {
  sql: [s('sql', 'SQL', 'sql'), s('items_to_return', 'Items to return', 'items')],
  form_fetch: [...form, scope],
  form_dml: [
    ...form,
    s('create_button', 'Create button', 'text'),
    s('save_button', 'Save button', 'text'),
    s('delete_button', 'Delete button', 'text'),
    scope,
  ],
  close_dialog: [],
  clear_state: [s('pages', 'Pages (JSON)', 'json')],
}

export const validationCommon: Field[] = [
  f('static_id', 'Static ID', 'text'),
  f('item_name', 'Item', 'item'),
  f('type', 'Type', 'select', { options: ['required', 'regex', 'sql_error', 'sql_exists', 'sql_not_exists'] }),
  f('message', 'Message', 'text'),
  f('condition', 'Condition', 'condition'),
]
const sqlExpr = [f('expression', 'SQL', 'sql')]
export const validationByType: Record<string, Field[]> = {
  required: [],
  regex: [f('expression', 'Pattern', 'text')],
  sql_error: sqlExpr,
  sql_exists: sqlExpr,
  sql_not_exists: sqlExpr,
}

export const computationCommon: Field[] = [
  f('static_id', 'Static ID', 'text'),
  f('item_name', 'Item', 'item'),
  f('point', 'Point', 'select', { options: ['load', 'submit'] }),
  f('type', 'Type', 'select', { options: ['static', 'sql'] }),
  f('condition', 'Condition', 'condition'),
]
export const computationByType: Record<string, Field[]> = {
  static: [f('expression', 'Value', 'text')],
  sql: sqlExpr,
}

export const daCommon: Field[] = [
  f('static_id', 'Static ID', 'text'),
  f('event', 'Event', 'select', { options: ['load', 'change', 'click', 'dialog_closed'] }),
  f('selector', 'Selector (JSON)', 'json'),
  f('client_condition', 'Client condition (JSON)', 'json'),
  f('auth_key', 'Auth key', 'authkey'),
  f('actions', 'Actions', 'daactions'),
]
export const daByEvent: Record<string, Field[]> = { load: [], change: [], click: [], dialog_closed: [] }
