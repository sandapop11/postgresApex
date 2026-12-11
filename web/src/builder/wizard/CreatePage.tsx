import { useState } from 'react'
import { Alert, Button, Checkbox, Group, Loader, NumberInput, Radio, SegmentedControl, Stack, Stepper, Text, TextInput } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import { ApiError } from '../../api/client'
import { usePage } from '../../render/PageView'
import type { RegionProps } from '../../render/registry'
import { builderApi } from '../api'
import type { WizardRequest } from '../types'

type Template = WizardRequest['template']

const TEMPLATES: { value: Template; label: string; hint: string }[] = [
  { value: 'blank', label: 'Blank page', hint: 'An empty page with one static region.' },
  { value: 'report', label: 'Report', hint: 'Read-only report on a table or view.' },
  { value: 'grid', label: 'Grid', hint: 'Interactive grid on a table or view.' },
  { value: 'form', label: 'Form', hint: 'Edit form for a table with a single-column primary key.' },
  { value: 'list_form', label: 'List with modal form', hint: 'A report plus a modal form page for its rows.' },
]

const ALIAS_RE = /^[A-Za-z0-9_-]{1,64}$/

const nextFree = (used: Set<number>, from = 1) => { let n = from; while (used.has(n)) n++; return n }
const aliasFor = (table: string) => table.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')

/** Create-page wizard (modal): template, table, numbers and names, then one createPage request. */
export default function CreatePage(_props: RegionProps) {
  const { closeDialog } = usePage()
  const app = useQuery({ queryKey: ['builder', 'app'], queryFn: builderApi.app, retry: false })
  const tables = useQuery({ queryKey: ['builder', 'tables'], queryFn: builderApi.tables, retry: false })
  const [step, setStep] = useState(0)
  const [template, setTemplate] = useState<Template>('report')
  const [table, setTable] = useState('')
  const [no, setNo] = useState<number | string>('')
  const [alias, setAlias] = useState('')
  const [title, setTitle] = useState('')
  const [mode, setMode] = useState<'normal' | 'modal'>('normal')
  const [formNo, setFormNo] = useState<number | string>('')
  const [formAlias, setFormAlias] = useState('')
  const [lovs, setLovs] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  if (app.isError) return <Alert color="red">{app.error.message}</Alert>
  if (app.isPending) return <Loader size="sm" />

  const needsTable = template !== 'blank'
  const isListForm = template === 'list_form'

  // Moving to the last step proposes the next free numbers and an alias from the table.
  const toDetails = () => {
    const used = new Set(app.data.pages.map((p) => p.no))
    const first = nextFree(used)
    const a = needsTable ? aliasFor(table) : ''
    setNo(first)
    setFormNo(nextFree(used, first + 1))
    setAlias(a)
    setFormAlias(a ? `${a}-form` : '')
    setTitle('')
    setError(null)
    setStep(2)
  }

  const numeric = (v: number | string) => (typeof v === 'number' ? v : 0)
  const problem =
    numeric(no) <= 0 ? 'Page number must be positive.'
      : !ALIAS_RE.test(alias) ? 'Alias may contain letters, digits, _ and - (up to 64).'
        : isListForm && (numeric(formNo) <= 0 || numeric(formNo) === numeric(no)) ? 'Form page number must be positive and differ from the page number.'
          : isListForm && !ALIAS_RE.test(formAlias) ? 'Form alias may contain letters, digits, _ and - (up to 64).'
            : isListForm && formAlias.toLowerCase() === alias.toLowerCase() ? 'Form alias must differ from the alias.'
              : null

  const submit = async () => {
    setBusy(true)
    setError(null)
    const req: WizardRequest = {
      template, no: numeric(no), alias, title, mode: isListForm ? 'normal' : mode,
      table: needsTable ? table : '',
      form_no: isListForm ? numeric(formNo) : 0, form_alias: isListForm ? formAlias : '',
      create_lovs: (template === 'form' || isListForm) && lovs,
    }
    try {
      const { pages } = await builderApi.createPage(req)
      closeDialog({ P2_PAGE: String(pages[0]) })
    } catch (e) {
      setError(e instanceof ApiError || e instanceof Error ? e.message : 'Create failed')
      setBusy(false)
    }
  }

  return (
    <Stack>
      <Stepper active={step} size="sm">
        <Stepper.Step label="Template" />
        <Stepper.Step label="Table" />
        <Stepper.Step label="Details" />
      </Stepper>

      {step === 0 && (
        <Stack>
          <Radio.Group value={template} onChange={(v) => setTemplate(v as Template)}>
            <Stack gap="xs">
              {TEMPLATES.map((t) => <Radio key={t.value} value={t.value} label={t.label} description={t.hint} />)}
            </Stack>
          </Radio.Group>
          <Group justify="flex-end">
            <Button onClick={() => (needsTable ? setStep(1) : toDetails())}>Next</Button>
          </Group>
        </Stack>
      )}

      {step === 1 && (
        <Stack>
          {tables.isPending && <Loader size="sm" />}
          {tables.isError && <Alert color="red">{tables.error.message}</Alert>}
          {tables.data && (
            <Radio.Group value={table} onChange={setTable}>
              <Stack gap="xs">
                {tables.data.map((t) => <Radio key={t.name} value={t.name} label={t.name} description={t.kind} />)}
              </Stack>
            </Radio.Group>
          )}
          <Group justify="space-between">
            <Button variant="default" onClick={() => setStep(0)}>Back</Button>
            <Button disabled={table === ''} onClick={toDetails}>Next</Button>
          </Group>
        </Stack>
      )}

      {step === 2 && (
        <Stack>
          {needsTable && <Text size="sm">Table: <b>{table}</b></Text>}
          <NumberInput label="Page number" min={1} allowDecimal={false} value={no} onChange={setNo} />
          <TextInput label="Alias" value={alias} onChange={(e) => setAlias(e.currentTarget.value)} />
          <TextInput label="Title" value={title} onChange={(e) => setTitle(e.currentTarget.value)} />
          {!isListForm && (
            <SegmentedControl aria-label="Mode" value={mode} onChange={(v) => setMode(v as 'normal' | 'modal')}
              data={[{ value: 'normal', label: 'Normal' }, { value: 'modal', label: 'Modal' }]} />
          )}
          {isListForm && (
            <>
              <NumberInput label="Form page number" min={1} allowDecimal={false} value={formNo} onChange={setFormNo} />
              <TextInput label="Form alias" value={formAlias} onChange={(e) => setFormAlias(e.currentTarget.value)} />
            </>
          )}
          {(template === 'form' || isListForm) && (
            <Checkbox label="Create LOVs for foreign keys" checked={lovs} onChange={(e) => setLovs(e.currentTarget.checked)} />
          )}
          {(error ?? problem) && <Alert color={error ? 'red' : 'yellow'}>{error ?? problem}</Alert>}
          <Group justify="space-between">
            <Button variant="default" onClick={() => setStep(needsTable ? 1 : 0)}>Back</Button>
            <Button loading={busy} disabled={busy || problem !== null} onClick={() => { void submit() }}>Create</Button>
          </Group>
        </Stack>
      )}
    </Stack>
  )
}
