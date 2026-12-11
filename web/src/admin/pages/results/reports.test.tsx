import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Schemas } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import PersonalReportPage from './PersonalReportPage'
import { periodQuery, readParams, writeParams } from './reportParams'
import { StatsTable } from './StatsTable'
import { TestResults } from './TestResults'

const stats = (over: Partial<Schemas['TestStats']>): Schemas['TestStats'] => ({
  test_id: 1, test_name: 'Отпуска', test_name_kk: null, project_id: 5, project_name: 'ЗУП', assigned: 3, started: 2,
  finished: 2, passed: 1, annulled: 1, attempts: 2, mean_percent: 62.5, median_percent: 62.5,
  distribution: [0, 0, 0, 0, 0, 1, 0, 0, 0, 1], ...over,
})

function wrap(node: React.ReactNode) {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>{node}</I18nProvider>
    </QueryClientProvider>,
  )
}

describe('параметры отчётов в адресе (решение 116)', () => {
  it('читает и пишет только заданные', () => {
    expect(readParams('?from=2026-12-01&x=1', ['from', 'to'])).toEqual({ from: '2026-12-01', to: '' })
    expect(writeParams('/r', { from: '2026-12-01', to: '' })).toBe('/r?from=2026-12-01')
    expect(writeParams('/r', {})).toBe('/r')
    const q = periodQuery({ from: '2026-12-01', to: '2026-12-01' })
    expect(new Date(q.to ?? '').getTime() - new Date(q.from ?? '').getTime()).toBe(24 * 3600 * 1000)
    expect(periodQuery({}).from).toBeUndefined()
  })
})

describe('сводка по тестированиям (FR-RJ-1)', () => {
  it('показывает счётчики, проценты и итог при нескольких тестированиях', () => {
    const total = stats({ test_id: null, test_name: null, project_id: null, project_name: null, assigned: 4 })
    wrap(<StatsTable tests={[stats({}), stats({ test_id: 2, test_name: 'Кадры', attempts: 0, mean_percent: null, median_percent: null })]} total={total} showProject />)
    const rows = screen.getAllByRole('row')
    expect(rows).toHaveLength(4)
    expect(within(rows[1]!).getAllByText('62.5 %')).toHaveLength(2)
    expect(within(rows[2]!).getAllByText('—').length).toBeGreaterThan(0)
    expect(within(rows[3]!).getByText('Итого')).toBeTruthy()
    expect(within(rows[3]!).getByText('4')).toBeTruthy()
  })

  it('без назначений — сообщение', () => {
    wrap(<StatsTable tests={[]} total={stats({ test_id: null })} />)
    expect(screen.getByText('За период назначений нет')).toBeTruthy()
  })
})

describe('персональный отчёт (FR-RP-1, FR-AN-4)', () => {
  it('показывает назначения и попытки, аннулированную — с меткой', async () => {
    const attempt = {
      id: 7, assignment_id: 3, number: 1, status: 'finished', lang: 'ru', started_at: '2026-12-09T05:00:00Z',
      deadline_at: null, finished_at: '2026-12-09T05:12:30Z', finish_reason: 'user', spent_sec: 750, score: 3, max_score: 3,
      percent: 100, passed: true, examinee_id: 11, full_name: 'Иванов Иван', login: 'ivanov', position: null, department: null,
      client_id: 2, client_name: 'ТОО Ромашка', project_id: 5, project_name: 'ЗУП', test_id: 9, test_name: 'Отпуска',
      test_name_kk: null, pass_mode: 'percent', pass_score: 70, training_group: null,
      annulment: { at: '2026-12-10T05:00:00Z', by: 'Админ', reason: 'Списал' },
    }
    mockApi((req) => {
      const path = new URL(req.url).pathname
      if (path.endsWith('/me')) return { status: 200, body: { id: 1, permissions: ['reports.personal', 'reports.attempt_details', 'reports.export'] } }
      if (path.endsWith('/projects')) return { status: 200, body: { items: [], total: 0 } }
      return {
        status: 200,
        body: {
          examinee: { id: 11, full_name: 'Иванов Иван', login: 'ivanov', client_id: 2, client_name: 'ТОО Ромашка', position: null, department: null, personnel_no: '42' },
          items: [
            {
              id: 3, test_id: 9, test_name: 'Отпуска', test_name_kk: null, project_id: 5, project_name: 'ЗУП', examinee_id: 11,
              full_name: 'Иванов Иван', login: 'ivanov', position: null, department: null, training_group: 'Группа 1',
              status: 'annulled', attempts_used: 1, attempts_total: 2, created_at: '2026-12-08T05:00:00Z',
              ends_at: '2026-12-20T05:00:00Z', time_zone: 'Asia/Almaty', attempts: [attempt],
            },
          ],
        },
      }
    })
    wrap(<PersonalReportPage id={11} />)
    expect(await screen.findByText('Персональный отчёт: Иванов Иван')).toBeTruthy()
    expect(screen.getByText('42')).toBeTruthy()
    const row = (await screen.findByRole('link', { name: 'попытка № 1' })).closest('tr')
    expect(row?.className).toContain('fs-annulled')
    expect(screen.getAllByText(/аннулирован/i).length).toBeGreaterThan(0)
    // FR-RE-1: выгрузка с теми же параметрами, что на экране.
    expect(screen.getByRole('link', { name: 'Скачать PDF' }).getAttribute('href')).toBe('/api/v1/reports/examinees/11/export?format=pdf')
    expect(screen.getByRole('link', { name: 'Скачать Excel' }).getAttribute('href')).toBe('/api/v1/reports/examinees/11/export?format=xlsx')
    // На кнопке — значок, подпись — только в доступном имени.
    expect(screen.getByRole('link', { name: 'Скачать PDF' }).textContent).toBe('PDF')
    expect(screen.getByRole('link', { name: 'Скачать PDF' }).querySelector('svg')).toBeTruthy()
  })

  it('без права «Выгрузка» кнопок нет', async () => {
    mockApi((req) => {
      const path = new URL(req.url).pathname
      if (path.endsWith('/me')) return { status: 200, body: { id: 1, permissions: ['reports.personal'] } }
      if (path.endsWith('/projects')) return { status: 200, body: { items: [], total: 0 } }
      return {
        status: 200,
        body: {
          examinee: { id: 11, full_name: 'Иванов Иван', login: 'ivanov', client_id: 2, client_name: 'ТОО Ромашка', position: null, department: null, personnel_no: null },
          items: [],
        },
      }
    })
    wrap(<PersonalReportPage id={11} />)
    expect(await screen.findByText('Персональный отчёт: Иванов Иван')).toBeTruthy()
    expect(screen.queryByRole('link', { name: 'Скачать PDF' })).toBeNull()
  })
})

describe('результаты тестирования (FR-RJ-7, FR-RJ-5)', () => {
  function setup(permissions: string[], rows: unknown[] = []) {
    mockApi((req) => {
      const path = new URL(req.url).pathname
      if (path.endsWith('/me')) return { status: 200, body: { id: 1, permissions } }
      if (path.endsWith('/questions'))
        return {
          status: 200,
          body: {
            items: [
              {
                question_id: 101, type: 'single', text: 'Что такое отпуск?', text_kk: null, weight: 1, issued: 4, answered: 3,
                correct: 1, partial: 0, score_percent: 25,
                options: [
                  { id: 1, text: 'Отдых', text_kk: null, correct: true, chosen: 1 },
                  { id: 2, text: 'Работа', text_kk: null, correct: false, chosen: 2 },
                ],
              },
            ],
          },
        }
      if (path.endsWith('/rows')) return { status: 200, body: { items: rows, total: rows.length } }
      return {
        status: 200,
        body: {
          test: { id: 9, name: 'Отпуска', name_kk: null, project_id: 5, project_name: 'ЗУП', client_id: 2, client_name: 'ТОО',
            status: 'published', pass_mode: 'percent', pass_score: 70, question_count: 10 },
          stats: stats({ test_id: null, test_name: null, project_id: null, project_name: null }),
          training_groups: ['Группа 1', 'Группа 2'],
        },
      }
    })
    wrap(<TestResults testId={9} projectId={5} />)
  }

  const attempt = { attempt_id: 55, score: 3, max_score: 3, percent: 100, passed: true, finished_at: '2026-12-09T05:12:30Z' }
  const row = {
    id: 3, test_id: 9, test_name: 'Отпуска', test_name_kk: null, project_id: 5, project_name: 'ЗУП', examinee_id: 11,
    full_name: 'Иванов Иван', login: 'ivanov', position: null, department: null, training_group: null, status: 'passed',
    attempts_used: 1, attempts_total: 1, created_at: '2026-12-09T05:00:00Z', ends_at: '2026-12-20T05:00:00Z',
    time_zone: 'Asia/Almaty', last: attempt, best: attempt, annulled_attempts: 0, certificate: null,
  }

  it('попытка открывается кнопкой «Открыть» в строке (этап 8)', async () => {
    setup(['reports.project', 'reports.attempt_details'], [row])
    const open = await screen.findAllByRole('link', { name: 'Открыть попытку: Иванов Иван' })
    expect(open.map((a) => a.getAttribute('href'))).toEqual(['/results/55', '/results/55'])
    expect(open[0]?.textContent).toBe('Открыть')
  })

  it('без права на детализацию кнопки «Открыть» нет', async () => {
    setup(['reports.project'], [row])
    expect(await screen.findAllByText(/100 %/)).toHaveLength(2)
    expect(screen.queryByRole('link', { name: /Открыть попытку/ })).toBeNull()
  })

  it('показывает сводку и аналитику вопросов с долей выбора вариантов', async () => {
    setup(['reports.project', 'reports.question_stats'])
    expect(await screen.findByText('Аналитика вопросов')).toBeTruthy()
    expect(await screen.findByText('Что такое отпуск?')).toBeTruthy()
    expect(screen.getByText(/Отдых — 1/).textContent).toContain('33.33 %')
    expect(screen.getByText('25 %')).toBeTruthy()
    expect(screen.getAllByText('Отпуска').length).toBeGreaterThan(0)
  })

  it('без права «Аналитика вопросов» её нет', async () => {
    setup(['reports.project'])
    expect(await screen.findByText('Тестируемые (0)')).toBeTruthy()
    expect(screen.queryByText('Аналитика вопросов')).toBeNull()
    expect(screen.queryByRole('link', { name: 'Скачать PDF' })).toBeNull()
  })

  it('выгрузка — с отбором экрана (FR-RE-1)', async () => {
    setup(['reports.project', 'reports.export'])
    expect(await screen.findByText('Тестируемые (0)')).toBeTruthy()
    expect((await screen.findByRole('link', { name: 'Скачать Excel' })).getAttribute('href')).toBe('/api/v1/reports/tests/9/export?format=xlsx')
    expect(screen.queryByRole('link', { name: 'Скачать протокол PDF' })).toBeNull()
  })

  it('протокол — с выбранной учебной группой (FR-RE-5, решение 129)', async () => {
    const user = userEvent.setup()
    setup(['reports.project', 'reports.export', 'reports.correct_answers', 'reports.question_stats', 'reports.protocol'])
    const link = await screen.findByRole('link', { name: 'Скачать протокол PDF' })
    expect(within(screen.getByRole('group', { name: 'Экспорт результатов' })).getByRole('checkbox', { name: 'С правильными ответами' })).toBeTruthy()
    expect(within(screen.getByRole('group', { name: 'Экспорт протокола' })).getByRole('link')).toBe(link)
    expect(link.getAttribute('href')).toBe('/api/v1/reports/tests/9/protocol')
    await user.click(await screen.findByRole('button', { name: /Учебная группа/ }))
    await user.click(await screen.findByRole('option', { name: 'Группа 2' }))
    await waitFor(() =>
      expect(screen.getByRole('link', { name: 'Скачать протокол PDF' }).getAttribute('href')).toBe(
        '/api/v1/reports/tests/9/protocol?training_group=%D0%93%D1%80%D1%83%D0%BF%D0%BF%D0%B0+2',
      ),
    )
  })
})
