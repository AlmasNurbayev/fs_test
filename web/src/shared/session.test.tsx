import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient, useLogout, useMe } from './session'
import { mockApi } from './testing'

const me = {
  id: 1, login: 'admin', full_name: 'Администратор', email: null, roles: ['admin'], permissions: [],
  client_scope: { all: true, client_ids: [] }, preferred_lang: 'ru', must_change_password: false,
}

function Probe() {
  const { data } = useMe()
  const logout = useLogout()
  if (data === undefined) return <p>загрузка</p>
  return data ? <button type="button" onClick={() => logout.mutate()}>{data.login}: выйти</button> : <p>экран входа</p>
}

describe('сессия', () => {
  it('после выхода приложение показывает экран входа', async () => {
    let loggedIn = true
    mockApi((req) => {
      if (req.url.endsWith('/me')) return loggedIn ? { status: 200, body: me } : { status: 401, body: { code: 'unauthenticated', message: 'x' } }
      loggedIn = false
      return { status: 204 }
    })
    const qc = createQueryClient()
    qc.setQueryData(['users'], { items: [] })
    render(
      <QueryClientProvider client={qc}>
        <Probe />
      </QueryClientProvider>,
    )
    await userEvent.setup().click(await screen.findByRole('button', { name: 'admin: выйти' }))
    expect(await screen.findByText('экран входа')).toBeTruthy()
    expect(qc.getQueryData(['users'])).toBeUndefined()
  })
})
