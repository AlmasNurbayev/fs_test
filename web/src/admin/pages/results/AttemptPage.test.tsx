import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import AttemptPage from './AttemptPage'
import type { AttemptReview } from './resultUtils'

const base: AttemptReview = {
  id: 7, assignment_id: 3, number: 1, status: 'finished', lang: 'ru',
  started_at: '2026-12-09T05:00:00Z', deadline_at: '2026-12-09T05:30:00Z', finished_at: '2026-12-09T05:12:30Z',
  finish_reason: 'user', spent_sec: 750, score: 1, max_score: 3, percent: 33.33, passed: false, annulment: null,
  examinee_id: 11, full_name: 'Иванов Иван', login: 'ivanov', position: 'Бухгалтер', department: 'Расчёт',
  client_id: 2, client_name: 'ТОО Ромашка', project_id: 5, project_name: 'ЗУП', test_id: 9, test_name: 'Отпуска',
  test_name_kk: null, pass_mode: 'percent', pass_score: 70, training_group: null, show_correct: true,
  questions: [
    {
      position: 1, question_id: 101, status: 'answered', flagged: false, issued_at: null, answered_at: null, score: 1, weight: 1,
      type: 'single', text: 'Что такое отпуск?', text_kk: 'Демалыс деген не?', explanation: 'Потому что', explanation_kk: null, image_ids: [],
      options: [
        { key: 'a', text: 'Отдых', text_kk: 'Демалыс', selected: true, correct: true },
        { key: 'b', text: 'Работа', text_kk: 'Жұмыс', selected: false, correct: false },
      ],
    },
    {
      position: 2, question_id: 102, status: 'skipped', flagged: true, issued_at: null, answered_at: null, score: 0, weight: 2,
      type: 'multi', text: 'Второй', text_kk: null, explanation: null, explanation_kk: null, image_ids: [],
      options: [
        { key: 'c', text: 'Да', text_kk: null, selected: false, correct: true },
        { key: 'd', text: 'Нет', text_kk: null, selected: false, correct: false },
      ],
    },
  ],
}

function setup(review: AttemptReview, permissions: string[] = ['reports.attempt_details']) {
  mockApi((req) => {
    const path = new URL(req.url).pathname
    if (path.endsWith('/me')) return { status: 200, body: { id: 1, permissions } }
    if (path.endsWith('/events')) return { status: 200, body: { items: [] } }
    return { status: 200, body: review }
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <AttemptPage id={7} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return userEvent.setup()
}

describe('детализация попытки (FR-RP-3)', () => {
  it('показывает итог, выбор, правильные ответы и баллы', async () => {
    setup(base)
    expect(await screen.findByText('Попытка № 1 — Иванов Иван')).toBeTruthy()
    expect(screen.getByText('1 из 3 (33.33 %)')).toBeTruthy()
    expect(screen.getByText('Не сдал')).toBeTruthy()
    expect(screen.getByText('12 мин 30 с')).toBeTruthy()
    expect(screen.getByText('Отдых').closest('li')?.className).toBe('fs-review__ok')
    expect(screen.getByText('Пропущен')).toBeTruthy()
    expect(screen.getByText('Баллы: 0 из 2')).toBeTruthy()
    expect(screen.getByText('Потому что')).toBeTruthy()
  })

  it('переключает язык, а без перевода показывает текст с пометкой (FR-LANG-7)', async () => {
    const user = setup(base)
    await user.click(await screen.findByRole('button', { name: 'казахский' }))
    expect(screen.getByText('Демалыс деген не?')).toBeTruthy()
    expect(screen.getByText('Демалыс')).toBeTruthy()
    expect(screen.getByText('На этом языке вопроса нет — показан текст на другом.')).toBeTruthy()
  })

  it('аннулированный результат — с датой, причиной и кто аннулировал (FR-AN-4)', async () => {
    setup({ ...base, annulment: { at: '2026-12-10T05:00:00Z', by: 'Петров', reason: 'Списывал' } })
    expect(await screen.findByText(/Аннулирован/)).toBeTruthy()
    expect(screen.getByText('Аннулировал: Петров. Причина: Списывал')).toBeTruthy()
  })

  it('журнал событий — вкладкой, если есть право', async () => {
    setup(base, ['reports.attempt_details', 'reports.attempt_events'])
    expect(await screen.findByRole('tab', { name: 'Журнал событий' })).toBeTruthy()
  })

  it('выгрузка по умолчанию без правильных ответов, с ними — по отметке (решение 125)', async () => {
    const user = setup(base, ['reports.attempt_details', 'reports.export', 'reports.correct_answers'])
    const pdf = await screen.findByRole('link', { name: 'Скачать PDF' })
    expect(pdf.getAttribute('href')).toBe('/api/v1/attempts/7/export?format=pdf')
    await user.click(screen.getByRole('checkbox', { name: 'С правильными ответами' }))
    const marked = screen.getByRole('link', { name: 'Скачать PDF с правильными ответами' })
    expect(marked.getAttribute('href')).toBe('/api/v1/attempts/7/export?answers=true&format=pdf')
  })

  it('без права на правильные ответы отметки нет', async () => {
    setup(base, ['reports.attempt_details', 'reports.export'])
    expect(await screen.findByRole('link', { name: 'Скачать PDF' })).toBeTruthy()
    expect(screen.queryByRole('checkbox', { name: 'С правильными ответами' })).toBeNull()
  })
})
