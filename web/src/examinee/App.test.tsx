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
  state: 'available', attempt_id: null, result: null, ...over,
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
    // Первый h2 — приветствие (решение 131), за ним группы.
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Добро пожаловать!', 'В процессе', 'Доступные', 'Завершённые',
    ])
    // Завершённое и просроченное не открываются.
    expect(screen.getAllByRole('link', { name: /Открыть|Продолжить/ }).map((a) => a.getAttribute('href'))).toEqual([
      '/assignments/2',
      '/assignments/1',
    ])
  })
})

describe('свои результаты (FR-RP-4, FR-T-10, FR-AN-5)', () => {
  const result = (over: Record<string, unknown>) => ({
    attempt_id: 1, assignment_id: 1, name: 'Отпуска', name_kk: null, number: 1, status: 'finished',
    started_at: '2026-12-09T05:00:00Z', finished_at: '2026-12-09T05:10:00Z', visibility: 'summary', annulled: false,
    score: 8, max_score: 10, percent: 80, passed: true, certificate: null, ...over,
  })

  it('показывает итог по настройке, аннулированную — без баллов', async () => {
    open('/results', {
      'GET /me': { status: 200, body: me },
      'GET /me/results': {
        status: 200,
        body: {
          items: [
            result({}),
            result({ attempt_id: 2, name: 'Кадры', annulled: true, score: null, max_score: null, percent: null, passed: null }),
            result({ attempt_id: 3, name: 'Табель', visibility: 'review', number: 2, certificate: { id: 41, number: '2026-000041' } }),
          ],
        },
      },
    })
    expect(await screen.findAllByText('8 из 10 · 80 % · пройдено')).toHaveLength(2)
    expect(screen.getByText('Результат аннулирован')).toBeTruthy()
    // Разбор — только у тестирования с разбором.
    const links = screen.getAllByRole('link', { name: 'Посмотреть результат' })
    expect(links).toHaveLength(1)
    expect(links[0]?.getAttribute('href')).toBe('/attempts/3/result')
    // FR-RP-4: свой отчёт в PDF.
    expect(screen.getByRole('link', { name: 'Скачать PDF' }).getAttribute('href')).toBe('/api/v1/me/results/export')
    // FR-RE-6: свой действующий сертификат.
    expect(screen.getByRole('link', { name: 'Скачать сертификат № 2026-000041' }).getAttribute('href')).toBe('/api/v1/me/certificates/41/pdf')
  })

  it('ссылка со списка тестирований', async () => {
    open('/', { 'GET /me': { status: 200, body: me }, 'GET /me/assignments': { status: 200, body: { items: [] } } })
    expect((await screen.findByRole('link', { name: 'Мои результаты' })).getAttribute('href')).toBe('/results')
  })

  it('начальная страница: профиль тестируемого, пустые поля не выводятся (FR-AT-1)', async () => {
    open('/', {
      'GET /me': { status: 200, body: me },
      'GET /me/profile': {
        status: 200,
        body: { full_name: 'Иванов Иван', client_name: 'ТОО «Ромашка»', position: 'Бухгалтер', department: null, organizer_name: 'ТОО «КИТ»' },
      },
      'GET /me/assignments': { status: 200, body: { items: [item({})] } },
    })
    const profile = await screen.findByRole('region', { name: 'Тестируемый' })
    expect(await screen.findByText('ТОО «Ромашка»')).toBeTruthy()
    expect(profile.textContent).toContain('Иванов Иван')
    expect(profile.textContent).toContain('Бухгалтер')
    expect(profile.textContent).not.toContain('Подразделение')
    expect(screen.getByRole('heading', { level: 1, name: 'Мои тестирования' })).toBeTruthy()
    // Приветствие с названием организатора и правила, пока есть что проходить (решение 131).
    const welcome = screen.getByRole('region', { name: 'Добро пожаловать!' })
    expect(welcome.textContent).toContain('Вы вошли в систему тестирования знаний ТОО «КИТ».')
    expect(welcome.textContent).toContain('нажмите «Открыть», а затем «Начать»')
    // Правила свёрнуты под спойлером, текст в разметке есть.
    const rules = screen.getByText('Как проходит тестирование').closest('details')
    expect(rules?.open).toBe(false)
    expect(rules?.textContent).toContain('Таймер не останавливается')
  })

  it('по ссылке профиль — над инструкцией', async () => {
    open('/', {
      'GET /me': { status: 200, body: { ...me, via_link: true } },
      'GET /me/profile': {
        status: 200,
        body: { full_name: 'Иванов Иван', client_name: 'ТОО «Ромашка»', position: null, department: 'Бухгалтерия', organizer_name: null },
      },
      'GET /me/assignments': { status: 200, body: { items: [item({})] } },
    })
    expect(await screen.findByText('Бухгалтерия')).toBeTruthy()
    expect(screen.getByRole('heading', { level: 1, name: 'Отпуска' })).toBeTruthy()
    expect(screen.queryByRole('heading', { level: 1, name: 'Мои тестирования' })).toBeNull()
    const welcome = screen.getByRole('region', { name: 'Добро пожаловать!' })
    expect(welcome.textContent).toContain('Вы вошли в систему тестирования знаний. Вам назначено тестирование')
  })

  it('без тестирований для прохождения — приветствие без правил', async () => {
    open('/', { 'GET /me': { status: 200, body: me }, 'GET /me/assignments': { status: 200, body: { items: [] } } })
    expect(await screen.findByRole('region', { name: 'Добро пожаловать!' })).toBeTruthy()
    expect(screen.queryByText('Как проходит тестирование')).toBeNull()
  })
})

describe('итог на карточке (решение 120)', () => {
  const finished = (result: MyAssignment['result']) =>
    item({ state: 'finished', attempts_used: 1, attempt_id: 7, result })

  it('по ссылке: итог сразу на карточке, ссылки на страницу результата без разбора нет', async () => {
    open('/', {
      'GET /me': { status: 200, body: { ...me, via_link: true } },
      'GET /me/assignments': {
        status: 200,
        body: { items: [finished({ annulled: false, review: false, score: 3, max_score: 6, percent: 50, passed: true })] },
      },
    })
    expect(await screen.findByText('Результат: 3 из 6 баллов, 50 % — пройдено')).toBeTruthy()
    expect(screen.queryByRole('link', { name: 'Разбор ошибок' })).toBeNull()
    expect(screen.queryByRole('link', { name: 'Мои результаты' })).toBeNull()
  })

  it('в списке: разбор — ссылкой, аннулированный — без баллов, «ничего» — сообщит организатор', async () => {
    open('/', {
      'GET /me': { status: 200, body: me },
      'GET /me/assignments': {
        status: 200,
        body: {
          items: [
            { ...finished({ annulled: false, review: true, score: 1, max_score: 4, percent: 25, passed: false }), id: 1 },
            { ...finished({ annulled: true, review: false, score: null, max_score: null, percent: null, passed: null }), id: 2, attempt_id: 8 },
            { ...finished({ annulled: false, review: false, score: null, max_score: null, percent: null, passed: null }), id: 3, attempt_id: 9 },
          ],
        },
      },
    })
    expect(await screen.findByText('Результат: 1 из 4 баллов, 25 % — не пройдено')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Разбор ошибок' }).getAttribute('href')).toBe('/attempts/7/result')
    expect(screen.getByText('Результат аннулирован')).toBeTruthy()
    expect(screen.getByText('Результат вам сообщит организатор.')).toBeTruthy()
  })

  it('без ошибок ссылки на разбор нет: он показывает только ошибки', async () => {
    open('/', {
      'GET /me': { status: 200, body: me },
      'GET /me/assignments': {
        status: 200,
        body: { items: [finished({ annulled: false, review: true, score: 3, max_score: 3, percent: 100, passed: true })] },
      },
    })
    expect(await screen.findByText('Результат: 3 из 3 баллов, 100 % — пройдено')).toBeTruthy()
    expect(screen.queryByRole('link', { name: 'Разбор ошибок' })).toBeNull()
  })
})
