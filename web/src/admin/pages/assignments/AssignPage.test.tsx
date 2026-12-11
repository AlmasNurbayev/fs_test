import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import AssignPage from './AssignPage'

const test = (firstAssignedAt: string | null, status = 'published') => ({
  id: 5, project_id: 2, project_name: 'ЗУП', project_active: true, client_id: 1, client_name: 'ТОО', name: 'Отпуска',
  name_kk: null, status, first_assigned_at: firstAssignedAt,
})

/** Страница назначения тестирования 5; posts — сколько раз ушёл POST /assignments. */
function setup(firstAssignedAt: string | null, status = 'published', permissions = ['assignments.manage', 'tests.manage']) {
  const posts: unknown[] = []
  window.history.pushState(null, '', '/assignments/new?test=5')
  mockApi(async (req) => {
    const path = new URL(req.url).pathname.replace('/api/v1', '')
    if (req.method === 'POST') {
      posts.push(await req.json())
      return { status: 201, body: { created: [], skipped: [] } }
    }
    if (path === '/tests/5/assignment-form')
      return {
        status: 200,
        body: {
          time_zone: 'Asia/Almaty', max_attempts: 1, training_groups: [],
          examinees: [{ id: 11, full_name: 'Иванов Иван', login: 'ivanov', personnel_no: null, position: null, department: null, assigned: false }],
        },
      }
    if (path === '/tests/5') return { status: 200, body: test(firstAssignedAt, status) }
    if (path === '/me') return { status: 200, body: { id: 1, permissions } }
    return { status: 200, body: { items: [], total: 0 } }
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <AssignPage />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), posts }
}

async function fillAndSubmit(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('checkbox', { name: 'ivanov' }))
  fireEvent.change(screen.getByLabelText(/^Завершение прохождения/), { target: { value: '2026-12-31T18:00' } })
  await user.click(screen.getByRole('button', { name: 'Назначить (1)' }))
}

describe('первое назначение блокирует тестирование (FR-T-14)', () => {
  it('спрашивает перед записью: «Нет» ничего не отправляет, «Да» назначает', async () => {
    const { user, posts } = setup(null)
    await fillAndSubmit(user)
    expect(await screen.findByRole('dialog', { name: 'Тестирование будет заблокировано' })).toBeTruthy()
    expect(screen.getByText(/первое назначение тестирования «Отпуска»/)).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Нет' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(posts).toHaveLength(0)

    await user.click(screen.getByRole('button', { name: 'Назначить (1)' }))
    await user.click(await screen.findByRole('button', { name: 'Да' }))
    await waitFor(() => expect(posts).toHaveLength(1))
  })

  it('у уже назначавшегося тестирования не спрашивает', async () => {
    const { user, posts } = setup('2026-12-01T00:00:00Z')
    await fillAndSubmit(user)
    await waitFor(() => expect(posts).toHaveLength(1))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})

describe('назначение черновика (решение 127)', () => {
  it('предупреждает и отправляет publish', async () => {
    const { user, posts } = setup(null, 'draft')
    expect(await screen.findByText('Тестирование — черновик: оно будет опубликовано вместе с назначением.')).toBeTruthy()
    await fillAndSubmit(user)
    expect(await screen.findByRole('dialog', { name: 'Тестирование будет опубликовано' })).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Да' }))
    await waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toMatchObject({ test_id: 5, publish: true })
  })

  it('без права на тестирования черновик не назначить', async () => {
    setup(null, 'draft', ['assignments.manage'])
    expect(await screen.findByText('Назначить можно только опубликованное тестирование')).toBeTruthy()
  })

  it('опубликованное — без publish', async () => {
    const { user, posts } = setup('2026-12-01T00:00:00Z')
    await fillAndSubmit(user)
    await waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toMatchObject({ publish: false })
  })
})
