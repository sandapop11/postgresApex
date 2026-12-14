import { Alert, Button, Group, Loader, Paper, Stack, Title } from '@mantine/core'
import type { RegionProps } from '../../render/registry'
import { builderApi } from '../api'
import { SaveDialogs } from '../designer/SaveBar'
import { CodeField } from '../props/CodeField'
import { FileListField } from '../props/FileListField'
import type { AppAttributes, BuilderApp } from '../types'
import { useAppDoc } from './appDoc'

const EMPTY: AppAttributes = { css_files: [], js_files: [], css: '', js: '' }
const pickAssets = (app: BuilderApp): AppAttributes => ({ ...EMPTY, ...app.assets })

/** Application attributes of the builder-edited app: CSS / JavaScript files and inline CSS / JavaScript, loaded on every page. */
export default function AppAttributesEditor({ region }: RegionProps) {
  const doc = useAppDoc(pickAssets, (a, hash) => builderApi.saveAssets(a, hash), 'Application attributes')
  const a = doc.draft
  if (doc.app.isError) return <Alert color="red">{doc.app.error.message}</Alert>
  if (!a) return <Loader size="sm" />
  const set = (p: Partial<AppAttributes>) => doc.setDraft({ ...a, ...p })
  return (
    <Paper withBorder p="md">
      <Group justify="space-between" mb="xs">
        <Title order={4}>{region.title || 'Application'}</Title>
        <Button disabled={!doc.dirty} loading={doc.saving} onClick={() => { void doc.save(a) }}>Save</Button>
      </Group>
      <SaveDialogs stale={doc.stale} error={doc.error} onReload={() => { void doc.reload() }} onCancel={doc.dismissStale} onDismissError={doc.dismissError} />
      <Stack gap="md">
        <FileListField label="CSS files" value={a.css_files} onChange={(v) => set({ css_files: v })} />
        <FileListField label="JavaScript files" value={a.js_files} onChange={(v) => set({ js_files: v })} />
        <CodeField label="Inline CSS" language="css" value={a.css} onChange={(v) => set({ css: v })} />
        <CodeField label="JavaScript: function and global variable declarations" language="js" value={a.js} onChange={(v) => set({ js: v })} />
      </Stack>
    </Paper>
  )
}
