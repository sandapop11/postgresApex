import { f, s, type Field } from './fields'

export const itemCommon: Field[] = [
  f('name', 'Name', 'text'),
  f('type', 'Type', 'select', {
    options: ['hidden', 'text', 'number', 'date', 'select', 'popup_lov', 'radio', 'checkbox', 'checkbox_group', 'multi_select',
      'switch', 'textarea', 'display_only', 'password', 'file', 'display_image'],
  }),
  f('region_static_id', 'Region', 'text'),
  f('label', 'Label', 'text'),
  f('col_span', 'Column span', 'span'),
  f('new_row', 'New row', 'bool'),
  f('position', 'Position', 'position'),
  f('source_type', 'Source type', 'select', { options: ['none', 'column', 'sql', 'static'] }),
  f('source', 'Source', 'sql'),
  f('default_value', 'Default value', 'text'),
  f('lov_name', 'List of values', 'lov'),
  f('required', 'Required', 'bool'),
  f('format', 'Format', 'text'),
  f('condition', 'Condition', 'condition'),
  f('auth_key', 'Auth key', 'authkey'),
]

const parent = [s('parent_items', 'Parent items', 'items')]
export const itemByType: Record<string, Field[]> = {
  hidden: [], text: [], textarea: [], password: [], file: [], display_image: [], display_only: [],
  checkbox: [], switch: [], radio: [], checkbox_group: [], multi_select: [],
  number: [s('decimals', 'Decimals', 'number')],
  date: [s('calendar', 'Calendar', 'select', { options: ['ad', 'bs', 'both'] }), s('with_time', 'With time', 'bool')],
  select: parent,
  popup_lov: parent,
}
