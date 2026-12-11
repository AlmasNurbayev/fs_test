import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { beforeEach, describe, expect, it } from 'vitest'

import type { Attempt, AttemptResult, IssuedQuestion, Me } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi, type Reply } from '@shared/testing'

import { App } from './App'
import { I18nProvider } from './i18n'

const me: Me = {
  id: 7, login: 'ivanov.ii', full_name: 'Иванов Иван', email: null, roles: ['examinee'], permissions: [],
  client_scope: { all: false, client_ids: [] }, preferred_lang: 'ru', must_change_password: false, via_link: false,
}

const NOW = '2026-12-09T10:00:00Z'
const DEADLINE = '2026-12-09T10:30:00Z'

const attempt = (over: Partial<Attempt> = {}): Attempt => ({
  id: 5, assignment_id: 1, number: 1, status: 'in_progress', lang: 'ru', name: 'Отпуска', started_at: NOW,
  deadline_at: DEADLINE, server_now: NOW, finished_at: null, finish_reason: null, last_seq: 0,
  questions: [
    { position: 1, status: 'not_issued', flagged: false },
    { position: 2, status: 'not_issued', flagged: false },
  ],
  ...over,
})

const question = (position: number, over: Partial<IssuedQuestion> = {}): IssuedQuestion => ({
  position, status: 'issued', flagged: false, selected_keys: [], last_seq: 0, deadline_at: DEADLINE, server_now: NOW,
  type: 'single', text: `Текст вопроса ${position}`, images: [],
  options: [{ key: 'k1', text: 'Первый' }, { key: 'k2', text: 'Второй' }],
  ...over,
})

type Handler = (req: Request) => Reply | Promise<Reply> | undefined

/** Приложение по адресу path; handlers — по порядку, первый ответивший побеждает. */
function open(path: string, ...handlers: Handler[]) {
  window.history.pushState(null, '', path)
  const api = mockApi(async (req) => {
    const url = new URL(req.url)
    for (const h of handlers) {
      const r = await h(req)
      if (r) return r
    }
    if (req.method === 'GET' && url.pathname === '/api/v1/me') return { status: 200, body: me }
    if (req.method === 'GET' && url.pathname === '/api/v1/me/assignments') return { status: 200, body: { items: [] } }
    return { status: 404, body: { code: 'not_found', message: `${req.method} ${url.pathname}` } }
  })
  render(
    <StrictMode>
      <QueryClientProvider client={createQueryClient()}>
        <I18nProvider>
          <App />
        </I18nProvider>
      </QueryClientProvider>
    </StrictMode>,
  )
  return api
}

const on = (method: string, path: string, reply: Reply | (() => Reply) | ((req: Request) => Reply)): Handler => (req) =>
  req.method === method && new URL(req.url).pathname === `/api/v1${path}` ? (typeof reply === 'function' ? reply(req) : reply) : undefined

const sent = (api: ReturnType<typeof mockApi>, method: string, path: string) =>
  api.mock.calls.map((c) => c[0] as Request).filter((r) => r.method === method && new URL(r.url).pathname === `/api/v1${path}`)

describe('прохождение тестирования', () => {
  beforeEach(() => localStorage.clear())

  it('выдаёт вопрос по одному, сохраняет ответ с seq и завершает после подтверждения (FR-AT-3, FR-AT-5, FR-AT-7)', async () => {
    const user = userEvent.setup()
    const api = open(
      '/attempts/5',
      on('GET', '/me/attempts/5', { status: 200, body: attempt() }),
      on('POST', '/me/attempts/5/questions/1/issue', { status: 200, body: question(1) }),
      on('POST', '/me/attempts/5/questions/2/issue', { status: 200, body: question(2, { type: 'multi' }) }),
      on('PUT', '/me/attempts/5/questions/1/answer', { status: 200, body: { ...question(1), status: 'answered', selected_keys: ['k2'], last_seq: 1 } }),
      on('POST', '/me/attempts/5/finish', { status: 200, body: attempt({ status: 'finished', finish_reason: 'user' }) }),
      on('GET', '/me/attempts/5/result', {
        status: 200,
        body: {
          attempt_id: 5, number: 1, name: 'Отпуска', lang: 'ru', finished_at: DEADLINE, finish_reason: 'user', visibility: 'none', annulled: false,
        } satisfies AttemptResult,
      }),
    )
    expect(await screen.findByRole('heading', { level: 1, name: 'Вопрос 1 из 2' })).toBeTruthy()
    expect(await screen.findByText('Текст вопроса 1')).toBeTruthy()
    // Содержимое второго вопроса не запрашивалось, пока до него не дошли (FR-AC-1).
    expect(sent(api, 'POST', '/me/attempts/5/questions/2/issue')).toHaveLength(0)
    expect(sent(api, 'POST', '/me/attempts/5/questions/1/issue')).toHaveLength(1)
    expect(screen.getByRole('timer').textContent).toMatch(/^\d{2}:\d{2}$/)

    await user.click(screen.getByRole('radio', { name: 'Второй' }))
    expect(await screen.findByText('Ответ сохранён')).toBeTruthy()
    const put = sent(api, 'PUT', '/me/attempts/5/questions/1/answer')
    expect(put).toHaveLength(1)
    expect(await put[0]!.json()).toEqual({ keys: ['k2'], seq: 1 })
    expect(screen.getByRole('button', { name: 'Вопрос 1: отвечен' })).toBeTruthy()

    await user.click(screen.getByRole('button', { name: 'Далее' }))
    expect(await screen.findByRole('checkbox', { name: 'Первый' })).toBeTruthy()
    expect(screen.getByText('Выберите все верные варианты ответа.')).toBeTruthy()

    // Предупреждение о неотвеченных (FR-AT-7); пока не подтверждено, попытка не завершается.
    await user.click(screen.getByRole('button', { name: 'Завершить тестирование' }))
    expect(screen.getByText('Вопросов без ответа: 1')).toBeTruthy()
    expect(sent(api, 'POST', '/me/attempts/5/finish')).toHaveLength(0)
    await user.click(screen.getByRole('button', { name: 'Вернуться к вопросам' }))
    await user.click(screen.getByRole('button', { name: 'Завершить тестирование' }))
    await user.click(screen.getByRole('button', { name: 'Завершить' }))
    expect(await screen.findByText('Тестирование завершено')).toBeTruthy()
    expect(window.location.pathname).toBe('/attempts/5/result')
  })

  it('после обрыва продолжает с того же места, номер запроса — после последнего применённого (FR-AT-5, FR-AC-5)', async () => {
    const user = userEvent.setup()
    const api = open(
      '/attempts/5',
      on('GET', '/me/attempts/5', {
        status: 200,
        body: attempt({ last_seq: 7, questions: [{ position: 1, status: 'answered', flagged: false }, { position: 2, status: 'issued', flagged: true }] }),
      }),
      on('POST', '/me/attempts/5/questions/2/issue', { status: 200, body: question(2, { flagged: true, last_seq: 7 }) }),
      on('PUT', '/me/attempts/5/questions/2/answer', { status: 200, body: { ...question(2), status: 'answered', last_seq: 8 } }),
    )
    // Первый неотвеченный — второй, а не первый.
    expect(await screen.findByRole('heading', { level: 1, name: 'Вопрос 2 из 2' })).toBeTruthy()
    await screen.findByText('Текст вопроса 2')
    expect(screen.getByRole('button', { name: 'Вопрос 2: не отвечен, отмечен «вернуться позже»' })).toBeTruthy()
    await user.click(screen.getByRole('radio', { name: 'Первый' }))
    await waitFor(() => expect(sent(api, 'PUT', '/me/attempts/5/questions/2/answer')).toHaveLength(1))
    expect(await sent(api, 'PUT', '/me/attempts/5/questions/2/answer')[0]!.json()).toEqual({ keys: ['k1'], seq: 8 })
  })

  it('несохранённый ответ не даёт завершить, пока его не повторят', async () => {
    const user = userEvent.setup()
    let fail = true
    open(
      '/attempts/5',
      on('GET', '/me/attempts/5', { status: 200, body: attempt() }),
      on('POST', '/me/attempts/5/questions/1/issue', { status: 200, body: question(1) }),
      on('PUT', '/me/attempts/5/questions/1/answer', () =>
        fail ? { status: 500, body: { code: 'internal', message: '' } } : { status: 200, body: { ...question(1), status: 'answered', selected_keys: ['k1'], last_seq: 2 } }),
    )
    await screen.findByText('Текст вопроса 1')
    await user.click(screen.getByRole('radio', { name: 'Первый' }))
    const alert = await screen.findByText(/Ответ не сохранён/)
    await user.click(screen.getByRole('button', { name: 'Завершить тестирование' }))
    expect(screen.getByRole('button', { name: 'Завершить' }).hasAttribute('disabled')).toBe(true)
    fail = false
    await user.click(within(alert.closest('[role="alert"]') as HTMLElement).getByRole('button', { name: 'Повторить' }))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Завершить' }).hasAttribute('disabled')).toBe(false))
  })

  it('закрытая сервером попытка ведёт к результату', async () => {
    open(
      '/attempts/5',
      on('GET', '/me/attempts/5', { status: 200, body: attempt({ status: 'finished', finish_reason: 'timeout' }) }),
      on('GET', '/me/attempts/5/result', { status: 409, body: { code: 'attempt_in_progress', message: '' } }),
    )
    await waitFor(() => expect(window.location.pathname).toBe('/attempts/5/result'))
  })
})

describe('результат', () => {
  beforeEach(() => localStorage.clear())

  const result = (over: Partial<AttemptResult>): AttemptResult => ({
    attempt_id: 5, number: 1, name: 'Отпуска', lang: 'ru', finished_at: DEADLINE, finish_reason: 'user', visibility: 'summary', annulled: false,
    score: 2, max_score: 4, percent: 50, passed: false, spent_sec: 125, pass_mode: 'percent', pass_score: 70, ...over,
  })

  it('итог: баллы, процент и вердикт (FR-SC-5, FR-AT-8)', async () => {
    open('/attempts/5/result', on('GET', '/me/attempts/5/result', { status: 200, body: result({}) }))
    expect(await screen.findByText('Тестирование не пройдено')).toBeTruthy()
    expect(screen.getByText('2 из 4')).toBeTruthy()
    expect(screen.getByText('50 %')).toBeTruthy()
    expect(screen.getByText('2 мин 5 с')).toBeTruthy()
    expect(screen.queryByText('Разбор ошибок')).toBeNull()
  })

  it('разбор показывает выбранный и, если разрешено, верный вариант, пояснение и пометку о картинке', async () => {
    open(
      '/attempts/5/result',
      on('GET', '/me/attempts/5/result', {
        status: 200,
        body: result({
          visibility: 'review_with_answers', finish_reason: 'timeout',
          mistakes: [{
            position: 2, type: 'single', text: 'Что оформляют?', explanation: 'Документ «Отпуск»', has_images: true,
            options: [{ key: 'a', text: 'Приказ', selected: true, correct: false }, { key: 'b', text: 'Отпуск', selected: false, correct: true }],
          }],
        }),
      }),
    )
    expect(await screen.findByText('Разбор ошибок')).toBeTruthy()
    expect(screen.getByText('Время вышло: засчитаны ответы, которые успели сохраниться.')).toBeTruthy()
    expect(screen.getByText('Приказ').parentElement!.textContent).toContain('ваш ответ')
    expect(screen.getByText('Отпуск').parentElement!.textContent).toContain('верный вариант')
    expect(screen.getByText('Документ «Отпуск»')).toBeTruthy()
    expect(screen.getByText(/после завершения она не показывается/)).toBeTruthy()
    expect(screen.getByText('Ответ неверный')).toBeTruthy()
    expect(screen.getByText('Приказ').closest('li')?.className).toBe('ui-review__wrong')
  })

  it('разбор без правильных ответов не красит выбор: среди выбранных может быть верный', async () => {
    open(
      '/attempts/5/result',
      on('GET', '/me/attempts/5/result', {
        status: 200,
        body: result({
          visibility: 'review',
          mistakes: [
            {
              position: 1, type: 'multi', text: 'Какие документы?', explanation: null, has_images: false,
              options: [{ key: 'a', text: 'Приказ', selected: true }, { key: 'b', text: 'Табель', selected: true }, { key: 'c', text: 'Счёт', selected: false }],
            },
            {
              position: 2, type: 'single', text: 'Что оформляют?', explanation: null, has_images: false,
              options: [{ key: 'a', text: 'Приказ', selected: false }, { key: 'b', text: 'Отпуск', selected: false }],
            },
          ],
        }),
      }),
    )
    expect(await screen.findByText('Ответ неверный')).toBeTruthy()
    expect(screen.getByText('Ответа нет')).toBeTruthy()
    expect(screen.getByText('Табель').closest('li')?.className).toBe('ui-review__chosen')
    expect(document.querySelector('.ui-review__wrong, .ui-review__ok')).toBeNull()
    expect(screen.queryByText(/верный вариант/)).toBeNull()
  })

  it('без показа результата — только сообщение о завершении', async () => {
    open('/attempts/5/result', on('GET', '/me/attempts/5/result', { status: 200, body: result({ visibility: 'none', score: undefined, max_score: undefined, percent: undefined, passed: undefined, spent_sec: undefined, pass_mode: undefined, pass_score: undefined }) }))
    expect(await screen.findByText('Тестирование завершено')).toBeTruthy()
    expect(screen.queryByText(/Баллы/)).toBeNull()
  })

  it('аннулированный результат — без баллов и причины (FR-AN-5)', async () => {
    open('/attempts/5/result', on('GET', '/me/attempts/5/result', { status: 200, body: result({ annulled: true, score: undefined, max_score: undefined, percent: undefined, passed: undefined, spent_sec: undefined, pass_mode: undefined, pass_score: undefined }) }))
    expect(await screen.findByText('Результат аннулирован')).toBeTruthy()
    expect(screen.queryByText(/Баллы/)).toBeNull()
  })
})

describe('старт попытки', () => {
  beforeEach(() => localStorage.clear())

  it('«Начать» отправляет выбранный язык и открывает попытку (FR-LANG-6)', async () => {
    const user = userEvent.setup()
    const item = {
      id: 1, name: 'Отпуска', name_kk: 'Демалыстар', description: null, description_kk: null, languages: ['ru', 'kk'], question_count: 2,
      time_limit_sec: 1800, pass_mode: 'percent', pass_score: 70, starts_at: null, ends_at: '2026-12-20T13:00:00Z', time_zone: 'Asia/Almaty',
      attempts_total: 1, attempts_used: 0, state: 'available', attempt_id: null,
    }
    const api = open(
      '/assignments/1',
      (req) => (req.method === 'GET' && new URL(req.url).pathname === '/api/v1/me/assignments' ? { status: 200, body: { items: [item] } } : undefined),
      on('POST', '/me/assignments/1/attempts', { status: 201, body: attempt() }),
      on('GET', '/me/attempts/5', { status: 200, body: attempt() }),
      on('POST', '/me/attempts/5/questions/1/issue', { status: 200, body: question(1) }),
    )
    await user.click(await screen.findByRole('radio', { name: 'Қазақша' }))
    await user.click(screen.getByRole('button', { name: 'Начать' }))
    expect(await screen.findByText('Текст вопроса 1')).toBeTruthy()
    expect(await sent(api, 'POST', '/me/assignments/1/attempts')[0]!.json()).toEqual({ lang: 'kk' })
    expect(window.location.pathname).toBe('/attempts/5')
  })
})
