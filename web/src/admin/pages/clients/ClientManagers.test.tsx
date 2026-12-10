import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { ClientManagers } from './ClientManagers'

function setup(items: unknown[]) {
  mockApi(() => ({ status: 200, body: { items } }))
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <ClientManagers clientId={3} />
      </I18nProvider>
    </QueryClientProvider>,
  )
}

describe('менеджеры клиента (решение 114)', () => {
  it('показывает привязанных, затем видящих всех, со ссылками на карточку пользователя', async () => {
    setup([
      { id: 5, login: 'ivanov', full_name: 'Иванов Иван', is_active: true, all_clients: false },
      { id: 6, login: 'petrov', full_name: 'Петров Пётр', is_active: false, all_clients: false },
      { id: 7, login: 'sidorov', full_name: 'Сидоров Сидор', is_active: true, all_clients: true },
    ])
    expect((await screen.findByRole('link', { name: 'Иванов Иван' })).getAttribute('href')).toBe('/users/5')
    expect(screen.getByText('Заблокирован')).toBeTruthy()
    expect(screen.getByText(/без ограничения по клиентам/)).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Сидоров Сидор' }).getAttribute('href')).toBe('/users/7')
    expect(screen.queryByText(/не привязан ни один менеджер/)).toBeNull()
  })

  it('без привязанных менеджеров так и пишет', async () => {
    setup([{ id: 7, login: 'sidorov', full_name: 'Сидоров Сидор', is_active: true, all_clients: true }])
    expect(await screen.findByText('К клиенту не привязан ни один менеджер.')).toBeTruthy()
  })
})
