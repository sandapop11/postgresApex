import { Alert, Input } from '@mantine/core'
import type { ClientItem } from '../api/types'
import { usePage } from './PageView'
import { getItem } from './registry'

// These render their own label next to the control.
const INLINE_LABEL = new Set(['checkbox', 'switch'])

/** Renders one item via the registry with its label, required marker and field errors. */
export function ItemHost({ item }: { item: ClientItem }) {
  const { hidden, errors } = usePage()
  if (item.type === 'hidden' || hidden.has(item.name)) return null
  const Comp = getItem(item.type)
  if (!Comp) {
    return (
      <Alert color="yellow" title={`Unsupported item type: ${item.type}`}>
        Item {item.name} cannot be displayed.
      </Alert>
    )
  }
  const msgs = errors.filter((e) => e.item.toUpperCase() === item.name.toUpperCase()).map((e) => e.message)
  const error = msgs.length ? msgs.join(' ') : undefined
  const inline = INLINE_LABEL.has(item.type)
  return (
    <Input.Wrapper id={item.name} label={inline ? undefined : item.label} withAsterisk={!!item.required && !inline} error={error}>
      <Comp item={item} />
    </Input.Wrapper>
  )
}
