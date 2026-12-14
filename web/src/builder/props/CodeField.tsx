import { Input } from '@mantine/core'
import CodeMirror from '@uiw/react-codemirror'
import { css } from '@codemirror/lang-css'
import { javascript } from '@codemirror/lang-javascript'

const extensions = { js: [javascript()], css: [css()] }

/** CodeMirror editor for page / application JavaScript or CSS. */
export function CodeField({ value, onChange, language, label, onBlur }: {
  value: string; onChange(v: string): void; language: 'js' | 'css'; label?: string; onBlur?: () => void
}) {
  const editor = (
    <CodeMirror value={value} onChange={onChange} onBlur={onBlur} extensions={extensions[language]} minHeight="80px"
      basicSetup={{ lineNumbers: true }} />
  )
  return label ? <Input.Wrapper label={label}>{editor}</Input.Wrapper> : editor
}
