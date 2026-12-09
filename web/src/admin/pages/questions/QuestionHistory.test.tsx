import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { QuestionHistory } from './QuestionHistory'

const base = { user_id: 1, user_name: 'Иванов Иван', changed: [], topic_id: null, import_id: null, source_question_id: null }

function setup(items: unknown[]) {
  mockApi(() => ({ status: 200, body: { items } }))
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <QuestionHistory id={5} version="v1" />
      </I18nProvider>
    </QueryClientProvider>,
  )
}

describe('история вопроса (FR-AUD-1)', () => {
  it('показывает, кто, когда и что изменил, и ссылки на импорт и исходный вопрос', async () => {
    setup([
      { ...base, id: 3, at: '2026-12-09T10:00:00Z', action: 'question.update', changed: ['text', 'options'], import_id: 12 },
      { ...base, id: 2, at: '2026-12-08T10:00:00Z', action: 'question.deactivate', user_name: null },
      { ...base, id: 1, at: '2026-12-07T10:00:00Z', action: 'question.create', source_question_id: 4 },
    ])
    expect(await screen.findByText(/Изменён: текст \(рус\.\), варианты ответа/)).toBeTruthy()
    expect(screen.getByText(/импортом № 12/)).toBeTruthy()
    expect(screen.getByText('система')).toBeTruthy()
    expect(screen.getByText('Выдача отключена')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'копией вопроса № 4' }).getAttribute('href')).toBe('/questions/4')
    expect(screen.getAllByText('Иванов Иван')).toHaveLength(2)
  })

  it('без записей объясняет, почему пусто', async () => {
    setup([])
    expect(await screen.findByText(/создан до ведения истории/)).toBeTruthy()
  })
})
