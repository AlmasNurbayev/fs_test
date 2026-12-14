import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import AssignmentsPage from './AssignmentsPage'

const summary = (id: number, name: string) => ({
  id, project_id: 2, project_name: 'ЗУП', client_id: 1, client_name: 'ТОО', name, name_kk: null, status: 'published',
})

/** Страница «Назначения»: параметры запросов списка назначений и поиска тестирований копятся в assignments и tests. */
function setup(search = '') {
  const assignments: URLSearchParams[] = []
  const tests: URLSearchParams[] = []
  window.history.pushState(null, '', '/assignments' + search)
  mockApi((req) => {
    const url = new URL(req.url)
    const path = url.pathname.replace('/api/v1', '')
    if (path === '/me') return { status: 200, body: { id: 1, permissions: ['assignments.manage', 'tests.manage'] } }
    if (path === '/tests/7') return { status: 200, body: summary(7, 'Отпуска') }
    if (path === '/tests') {
      tests.push(url.searchParams)
      return { status: 200, body: { items: [summary(7, 'Отпуска'), summary(8, 'Кадры')], total: 2 } }
    }
    if (path === '/assignments') assignments.push(url.searchParams)
    return { status: 200, body: { items: [], total: 0 } }
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <AssignmentsPage />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), assignments, tests }
}

describe('фильтр назначений по тестированию', () => {
  it('выбор тестирования — первым полем, отбор уходит в адрес и в запрос', async () => {
    const { user, assignments } = setup()
    const input = await screen.findByRole('combobox', { name: 'Тестирование' })
    expect(screen.getAllByRole('combobox')[0]).toBe(input)
    await user.click(input)
    await user.click(await screen.findByRole('option', { name: /^Кадры/ }))
    await waitFor(() => expect(window.location.search).toBe('?test=8'))
    await waitFor(() => expect(assignments.at(-1)?.get('test_id')).toBe('8'))
  })

  it('из адреса показывает выбранное тестирование и ищет по названию', async () => {
    const { user, tests } = setup('?test=7')
    const input = await screen.findByRole('combobox', { name: 'Тестирование' })
    await waitFor(() => expect((input as HTMLInputElement).value).toBe('Отпуска'))
    expect(screen.getByRole('link', { name: 'Карточка тестирования' }).getAttribute('href')).toBe('/tests/7')
    await user.clear(input)
    await user.type(input, 'кад')
    await waitFor(() => expect(tests.at(-1)?.get('q')).toBe('кад'))
    await user.clear(input)
    await user.click(await screen.findByRole('option', { name: 'Все тестирования' }))
    await waitFor(() => expect(window.location.search).toBe(''))
  })
})
