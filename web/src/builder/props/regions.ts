import { f, s, type Field } from './fields'

export const regionCommon: Field[] = [
  f('static_id', 'Static ID', 'text'),
  f('type', 'Type', 'select', { options: ['static', 'breadcrumb', 'form', 'report', 'grid', 'chart', 'json_form'] }),
  f('title', 'Title', 'text'),
  f('col_span', 'Column span', 'span'),
  f('source_type', 'Source type', 'select', { options: ['none', 'sql', 'table'] }),
  f('source', 'Source', 'sql'),
  s('columns', 'Item columns', 'number'),
  f('columns', 'Columns (JSON)', 'json'),
  f('condition', 'Condition', 'condition'),
  f('auth_key', 'Auth key', 'authkey'),
]

export const regionByType: Record<string, Field[]> = {
  static: [s('template', 'Template', 'textarea'), s('raw_html', 'Template is HTML', 'bool')],
  breadcrumb: [],
  form: [s('table', 'Table', 'table'), s('pk_column', 'PK column', 'column')],
  report: [s('page_size', 'Page size', 'number')],
  grid: [s('page_size', 'Page size', 'number'), s('export', 'Export', 'bool', { default: true })],
  chart: [
    s('chart_type', 'Chart type', 'select', { options: ['bar', 'line', 'pie', 'area'] }),
    s('label_column', 'Label column', 'text'),
    s('value_columns', 'Value columns (JSON)', 'json'),
  ],
  json_form: [s('schema_sql', 'Schema SQL', 'sql'), s('item', 'Item', 'item')],
}
