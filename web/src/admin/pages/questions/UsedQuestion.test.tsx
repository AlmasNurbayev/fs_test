import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Question, QuestionBody } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { UsedQuestion } from './UsedQuestion'

const used = {
  id: 3,
  topic_id: 7,
  owner_client_id: null,
  type: 'single',
  text: 'Чем оформляется отпуск?',
  text_kk: null,
  explanation: null,
  explanation_kk: null,
  weight: 1,
  difficulty: null,
  software_id: null,
  software_short_name: null,
  version_from_id: null,
  version_to_id: null,
  version_from: null,
  version_to: null,
  is_active: true,
  first_used_at: '2026-12-01T00:00:00Z',
  options: [
    { text: 'Приказ', text_kk: null, is_correct: true },
    { text: 'Письмо', text_kk: null, is_correct: false },
  ],
  images: [],
} as unknown as Question

function setup(question: Question) {
  const bodies: QuestionBody[] = []
  mockApi(async (req) => {
    if (req.method !== 'PUT') return { status: 200, body: { items: [], total: 0 } }
    bodies.push((await req.json()) as QuestionBody)
    return { status: 200, body: question }
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <UsedQuestion question={question} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), bodies }
}

describe('использованный вопрос', () => {
  it('добавляет отсутствовавший перевод, не трогая русский текст (FR-LANG-4)', async () => {
    const { user, bodies } = setup(used)
    await user.type(screen.getByLabelText('Текст вопроса (каз)'), 'Демалыс немен рәсімделеді?')
    await user.type(screen.getByLabelText('Вариант 1 (каз)'), 'Бұйрық')
    await user.type(screen.getByLabelText('Вариант 2 (каз)'), 'Хат')
    expect(screen.queryByLabelText('Пояснение к правильному ответу (каз)')).toBeNull() // переводить нечего
    await user.click(screen.getByRole('button', { name: 'Сохранить' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toMatchObject({
      text: 'Чем оформляется отпуск?',
      text_kk: 'Демалыс немен рәсімделеді?',
      options: [
        { text: 'Приказ', text_kk: 'Бұйрық' },
        { text: 'Письмо', text_kk: 'Хат' },
      ],
    })
  })

  it('добавляет русский язык и пояснение вопросу на казахском', async () => {
    const { user, bodies } = setup({
      ...used,
      text: null,
      text_kk: 'Сұрақ',
      explanation_kk: 'Түсіндірме',
      options: [
        { text: null, text_kk: 'Бұйрық', is_correct: true },
        { text: null, text_kk: 'Хат', is_correct: false },
      ],
    })
    await user.type(screen.getByLabelText('Текст вопроса (рус)'), 'Вопрос')
    await user.type(screen.getByLabelText('Вариант 1 (рус)'), 'Приказ')
    await user.type(screen.getByLabelText('Вариант 2 (рус)'), 'Письмо')
    await user.type(screen.getByLabelText('Пояснение к правильному ответу (рус)'), 'Приказом')
    await user.click(screen.getByRole('button', { name: 'Сохранить' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toMatchObject({
      text: 'Вопрос',
      text_kk: 'Сұрақ',
      explanation: 'Приказом',
      explanation_kk: 'Түсіндірме',
      options: [
        { text: 'Приказ', text_kk: 'Бұйрық' },
        { text: 'Письмо', text_kk: 'Хат' },
      ],
    })
  })

  it('не даёт менять заполненный перевод', () => {
    setup({
      ...used,
      text_kk: 'Сұрақ',
      options: [
        { text: 'Приказ', text_kk: 'Бұйрық', is_correct: true },
        { text: 'Письмо', text_kk: 'Хат', is_correct: false },
      ],
    })
    expect(screen.getByText('Бұйрық')).toBeTruthy()
    expect(screen.queryByLabelText('Текст вопроса (каз)')).toBeNull()
    expect(screen.queryByLabelText('Вариант 1 (каз)')).toBeNull()
  })
})
