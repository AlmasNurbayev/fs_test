import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { beforeEach, describe, expect, it } from 'vitest'
import { Router } from 'wouter'

import type { Me, MyAssignment } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi, type Reply } from '@shared/testing'

import { App } from './App'
import { I18nProvider } from './i18n'

const me: Me = {
  id: 7, login: 'ivanov.ii', full_name: 'Иванов Иван', email: null, roles: ['examinee'], permissions: [],
  client_scope: { all: false, client_ids: [] }, preferred_lang: 'ru', must_change_password: false, via_link: false,
}

const item = (over: Partial<MyAssignment>): MyAssignment => ({
  id: 1, name: 'Отпуска', name_kk: 'Демалыстар', description: 'Читайте внимательно', description_kk: 'Мұқият оқыңыз',
  languages: ['ru', 'kk'], question_count: 10, time_limit_sec: 1800, pass_mode: 'percent', pass_score: 70,
  starts_at: null, ends_at: '2026-12-20T13:00:00Z', time_zone: 'Asia/Almaty', attempts_total: 1, attempts_used: 0,
  state: 'available', attempt_id: null, ...over,
})

/** Приложение с адресом path; replies — ответы по «МЕТОД путь». */
function open(path: string, replies: Record<string, Reply>) {
  window.history.pushState(null, '', path)
  const api = mockApi((req) => {
    const key = `${req.method} ${new URL(req.url).pathname.replace('/api/v1', '')}`
    return replies[key] ?? { status: 404, body: { code: 'not_found', message: key } }
  })
  render(
    <StrictMode>
      <QueryClientProvider client={createQueryClient()}>
        <I18nProvider>
          <Router>
            <App />
          </Router>
        </I18nProvider>
      </QueryClientProvider>
    </StrictMode>,
  )
  return api
}

const requests = (api: ReturnType<typeof mockApi>) =>
  api.mock.calls.map((c) => `${(c[0] as Request).method} ${new URL((c[0] as Request).url).pathname}`)

describe('интерфейс тестируемого', () => {
  beforeEach(() => localStorage.clear())

  it('по ссылке сразу открывает инструкцию, токен уходит из адреса (FR-AS-4, FR-AT-2)', async () => {
    const api = open('/link#secret-token', {
      'GET /me': { status: 401, body: { code: 'unauthenticated', message: '' } },
      'POST /auth/link': { status: 200, body: { ...me, via_link: true } },
      'GET /me/assignments': { status: 200, body: { items: [item({})] } },
    })
    expect(await screen.findByRole('heading', { level: 1, name: 'Отпуска' })).toBeTruthy()
    expect(window.location.pathname + window.location.hash).toBe('/')
    expect(screen.getByText('Читайте внимательно')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Начать' }).hasAttribute('disabled')).toBe(false)
    // Одна сессия, даже в строгом режиме с повторным запуском эффектов.
    expect(requests(api).filter((r) => r === 'POST /api/v1/auth/link')).toHaveLength(1)
    const sent = api.mock.calls.map((c) => c[0] as Request).find((r) => r.url.endsWith('/auth/link'))!
    expect(await sent.json()).toEqual({ token: 'secret-token' })

    // Название и инструкция — на выбранном языке тестирования (FR-LANG-5, FR-LANG-6).
    await userEvent.setup().click(screen.getByRole('radio', { name: 'Қазақша' }))
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Демалыстар')
    expect(screen.getByText('Мұқият оқыңыз')).toBeTruthy()
  })

  it('ещё не открывшаяся ссылка говорит, когда откроется', async () => {
    open('/link#secret-token', {
      'GET /me': { status: 401, body: { code: 'unauthenticated', message: '' } },
      'POST /auth/link': {
        status: 409,
        body: { code: 'link_not_started', message: '', details: { starts_at: '2026-12-10T04:00:00Z', time_zone: 'Asia/Almaty' } },
      },
    })
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('ещё не открыто')
    expect(alert.textContent).toContain('10.12.2026, 09:00')
  })

  it('«Мои тестирования» раскладывает назначения по группам (FR-AT-1)', async () => {
    open('/', {
      'GET /me': { status: 200, body: me },
      'GET /me/assignments': {
        status: 200,
        body: {
          items: [
            item({ id: 3, name: 'Просроченное', state: 'expired' }),
            item({ id: 2, name: 'Идущее', state: 'in_progress', attempts_used: 1 }),
            item({ id: 1, name: 'Новое' }),
          ],
        },
      },
    })
    await screen.findByRole('heading', { name: 'Новое' })
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual(['В процессе', 'Доступные', 'Завершённые'])
    // Завершённое и просроченное не открываются.
    expect(screen.getAllByRole('link', { name: /Открыть|Продолжить/ }).map((a) => a.getAttribute('href'))).toEqual([
      '/assignments/2',
      '/assignments/1',
    ])
  })
})
