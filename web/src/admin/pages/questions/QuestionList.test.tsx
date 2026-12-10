import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { Router } from 'wouter'
import { memoryLocation } from 'wouter/memory-location'

import type { QuestionSummary } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { AriaRouter } from '../../AriaRouter'
import { I18nProvider } from '../../i18n'
import { QuestionList } from './QuestionList'

const question = (id: number, text: string): QuestionSummary => ({
  id,
  text,
  topic_id: 1,
  topic_name: 'Отпуска',
  owner_client_id: null,
  owner_name: null,
  type: 'single',
  weight: 1,
  difficulty: null,
  software_id: null,
  software_short_name: null,
  version_from_id: null,
  version_to_id: null,
  version_from: null,
  version_to: null,
  is_active: true,
  first_used_at: null,
  text_kk: null,
  options_count: 2, images_count: 0,
  source_question_id: null,
  created_at: '2026-12-07T10:00:00Z',
  updated_at: '2026-12-07T10:00:00Z',
})

function setup(path = '/questions') {
  const requests: { url: URL; body: unknown }[] = []
  mockApi(async (req) => {
    const url = new URL(req.url)
    const body = req.method === 'POST' ? await req.json() : undefined
    requests.push({ url, body })
    if (url.pathname.endsWith('/questions/bulk')) {
      return {
        status: 409,
        body: { code: 'bulk_rejected', message: 'x', details: { items: [{ id: 2, code: 'question_used' }] } },
      }
    }
    if (url.pathname.endsWith('/questions')) {
      return { status: 200, body: { items: [question(2, 'Второй вопрос'), question(1, 'Первый вопрос')], total: 2 } }
    }
    return { status: 200, body: { items: [], total: 0 } }
  })
  const [pathname, searchPath] = path.split('?')
  const location = memoryLocation({ path: pathname, searchPath, record: true })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <Router hook={location.hook}>
          <AriaRouter>
            <QuestionList />
          </AriaRouter>
        </Router>
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), requests, history: location.history! }
}

describe('список вопросов (FR-Q-5)', () => {
  it('берёт фильтры из адреса и пишет в него поиск', async () => {
    const { user, requests, history } = setup('/questions?type=multi&page=3')
    await screen.findByText('Первый вопрос')
    expect(requests.find((r) => r.url.pathname.endsWith('/questions'))?.url.searchParams.get('type')).toBe('multi')

    await user.type(screen.getByRole('searchbox'), 'отпуск{Enter}')
    // Поиск начинает с первой страницы.
    await waitFor(() => expect(history.at(-1)).toBe('/questions?type=multi&q=%D0%BE%D1%82%D0%BF%D1%83%D1%81%D0%BA'))
  })

  it('фильтрует по владельцу и говорит, когда у него нет тем (FR-OWN-4)', async () => {
    const { user, requests, history } = setup()
    await screen.findByText('Первый вопрос')
    await user.click(screen.getByRole('button', { name: /Показать клиентов/ }))
    await user.click(await screen.findByRole('option', { name: 'Библиотека организатора' }))
    await waitFor(() => expect(history.at(-1)).toBe('/questions?owner=org'))
    await waitFor(() =>
      expect(requests.some((r) => r.url.pathname.endsWith('/questions') && r.url.searchParams.get('owner') === 'org')).toBe(true),
    )
    expect(await screen.findByRole('button', { name: /Тем нет/ })).toBeTruthy()
  })

  it('выгружает выбранную тему без подтем (FR-IMP-9)', async () => {
    setup('/questions?topic=7&subtopics=1')
    await screen.findByText('Первый вопрос')
    expect(screen.getByRole('link', { name: 'Выгрузить вопросы темы в Excel' }).getAttribute('href')).toBe('/api/v1/topics/7/export')
  })

  it('без выбранной темы кнопка выгрузки неактивна и подсказывает, что выбрать', async () => {
    setup('/questions')
    await screen.findByText('Первый вопрос')
    expect(screen.queryByRole('link', { name: 'Выгрузить вопросы темы в Excel' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Выгрузить вопросы темы в Excel' }).hasAttribute('disabled')).toBe(true)
    expect(screen.getByText('Для выгрузки выберите владельца и тему в фильтрах')).toBeTruthy()
  })

  it('ссылка открывает вопрос, не отмечая его', async () => {
    const { user, history } = setup()
    await user.click(await screen.findByRole('link', { name: 'Первый вопрос' }))
    expect(history.at(-1)).toBe('/questions/1')
    expect(screen.queryByText(/Отмечено/)).toBeNull()
  })

  it('называет вопросы, мешающие массовому действию, и даёт снять с них отметки', async () => {
    const { user, requests } = setup()
    await screen.findByText('Первый вопрос')
    await user.click(screen.getByRole('checkbox', { name: 'Отметить все на странице' }))
    expect(screen.getByText('Отмечено: 2')).toBeTruthy()

    await user.click(screen.getByRole('button', { name: 'Удалить' }))
    await user.click(screen.getByRole('button', { name: 'Да' }))
    expect(await screen.findByText(/был в попытках/)).toBeTruthy()
    expect(requests.find((r) => r.url.pathname.endsWith('/bulk'))?.body).toEqual({ action: 'delete', ids: [2, 1] })

    await user.click(screen.getByRole('button', { name: 'Снять отметки с этих вопросов' }))
    expect(screen.getByText('Отмечено: 1')).toBeTruthy()
    expect(screen.queryByText(/был в попытках/)).toBeNull()
  })
})
