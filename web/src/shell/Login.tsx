import { useEffect, useState, type FormEvent } from 'react'
import { Alert, Button, Center, Paper, PasswordInput, Stack, TextInput, Title } from '@mantine/core'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { login } from '../api/client'
import { landingPath } from './Home'

/** Only same-origin absolute paths are followed after login (no open redirect). */
export function safeNext(next: string | null, fallback: string): string {
  return next && next.startsWith('/') && !next.startsWith('//') && next[1] !== String.fromCharCode(92) ? next : fallback
}

export function Login() {
  const { ws = '' } = useParams()
  const [search] = useSearchParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  // Reached by logout or an expired session: drop everything cached for the previous user.
  useEffect(() => { qc.clear() }, [qc])
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const me = await login(ws, username, password)
      qc.clear() // nothing cached for a previous user survives
      navigate(safeNext(search.get('next'), landingPath(ws, me.apps)), { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Center mih="100vh">
      <Paper withBorder p="xl" w={360}>
        <form onSubmit={onSubmit}>
          <Stack>
            <Title order={3}>Sign in to {ws}</Title>
            {error && <Alert color="red">{error}</Alert>}
            <TextInput label="Username" value={username} onChange={(e) => setUsername(e.currentTarget.value)} autoFocus required />
            <PasswordInput label="Password" value={password} onChange={(e) => setPassword(e.currentTarget.value)} required />
            <Button type="submit" loading={busy}>Sign in</Button>
          </Stack>
        </form>
      </Paper>
    </Center>
  )
}
