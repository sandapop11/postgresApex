export type FieldKind =
  | 'text' | 'textarea' | 'number' | 'bool' | 'select' | 'span' | 'sql' | 'table' | 'column'
  | 'lov' | 'item' | 'items' | 'page' | 'authkey' | 'condition' | 'nav' | 'json'
  | 'regions' | 'buttons' | 'button' | 'process' | 'daactions' | 'js' | 'css' | 'filelist' | 'position'
/** `key` is a property of the component, or of its `settings` when `inSettings`. */
export interface Field { key: string; label: string; kind: FieldKind; inSettings?: boolean; options?: string[]; default?: boolean }
export interface KindSchema { common: Field[]; byType: Record<string, Field[]> }

export const f = (key: string, label: string, kind: FieldKind, extra: Partial<Field> = {}): Field => ({ key, label, kind, ...extra })
/** A field stored under `settings`. */
export const s = (key: string, label: string, kind: FieldKind, extra: Partial<Field> = {}): Field =>
  ({ key, label, kind, inSettings: true, ...extra })
