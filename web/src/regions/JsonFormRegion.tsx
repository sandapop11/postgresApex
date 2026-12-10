import { useEffect, useMemo, useRef, useState } from 'react'
import { Alert, Loader, Paper, Title } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import Form from '@rjsf/mantine'
import validator from '@rjsf/validator-ajv8'
import { toErrorSchema, type ErrorSchema, type RJSFSchema, type UiSchema } from '@rjsf/utils'
import { getJsonFormSchema } from '../api/client'
import { usePage } from '../render/PageView'
import type { RegionProps } from '../render/registry'

function parse(s: string | undefined): Record<string, unknown> {
  try {
    const v: unknown = JSON.parse(s || '{}')
    return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : {}
  } catch { return {} }
}

/**
 * JSON-schema form bound to one item (settings.item): the item holds the document as a JSON string, so a normal
 * form_dml process saves it to a jsonb column. Schema validation errors block page submit (pre-submit validator).
 */
export function JsonFormRegion({ region, children }: RegionProps) {
  const { ws, app, pageNo, values, setValue, registerPreSubmit } = usePage()
  const item = String(region.settings.item ?? '')
  // The schema may bind other page items but not the document itself, so editing never refetches it.
  const rest = Object.fromEntries(Object.entries(values).filter(([k]) => k !== item))
  const q = useQuery({
    queryKey: ['jsonform', ws, app, String(pageNo), region.static_id, rest],
    queryFn: () => getJsonFormSchema(ws, app, pageNo, region.static_id, rest),
    retry: false,
  })
  const text = values[item]
  const formData = useMemo(() => parse(text), [text])
  const [shown, setShown] = useState<ErrorSchema | undefined>()
  const latest = useRef({ schema: q.data?.schema, formData })
  latest.current = { schema: q.data?.schema, formData }

  useEffect(() => registerPreSubmit(() => {
    const { schema, formData: data } = latest.current
    if (!schema || !item) return []
    const { errors } = validator.validateFormData(data, schema as RJSFSchema)
    if (errors.length === 0) return []
    setShown(toErrorSchema(errors)) // shown inline until the next edit
    return errors.map((e) => ({ item, message: `${e.property ?? ''} ${e.message ?? 'is invalid'}`.trim() }))
  }), [registerPreSubmit, item])

  const uiSchema = useMemo<UiSchema>(
    () => ({ ...(q.data?.ui_schema as UiSchema | undefined), 'ui:submitButtonOptions': { norender: true } }), [q.data])

  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      {q.isPending && <Loader size="sm" />}
      {q.isError && <Alert color="red" role="alert">{q.error instanceof Error ? q.error.message : String(q.error)}</Alert>}
      {q.data && (
        <Form
          tagName="div"
          schema={q.data.schema as RJSFSchema}
          uiSchema={uiSchema}
          validator={validator}
          formData={formData}
          extraErrors={shown}
          onChange={(e) => { setShown(undefined); if (item) setValue(item, JSON.stringify(e.formData ?? {})) }}
        />
      )}
      {children}
    </Paper>
  )
}
