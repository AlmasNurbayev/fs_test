import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import type { Question, QuestionBody } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { QuestionEditor } from './QuestionEditor'
import { emptyQuestion } from './questionForm'

function setup() {
  mockApi(() => ({ status: 200, body: { items: [], total: 0 } }))
  const send = vi.fn<(body: QuestionBody) => Promise<Question>>().mockResolvedValue({ id: 1 } as Question)
  const onSaved = vi.fn<(q: Question) => void>()
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <QuestionEditor ownerClientId={null} defaults={emptyQuestion(7)} submitLabel="Создать" send={send} onSaved={onSaved} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), send, onSaved }
}

describe('форма вопроса', () => {
  it('проверяет варианты и отправляет один правильный ответ (FR-Q-2, FR-Q-4)', async () => {
    const { user, send, onSaved } = setup()
    await user.type(screen.getByLabelText(/Текст вопроса/), 'Каким документом оформляется отпуск?')
    await user.type(screen.getByLabelText('Вариант 1'), 'Отпуск')
    await user.type(screen.getByLabelText('Вариант 2'), 'Приказ')
    await user.click(screen.getByRole('button', { name: 'Создать' }))
    expect(await screen.findByText('Отметьте правильный вариант')).toBeTruthy()
    expect(send).not.toHaveBeenCalled()

    const [first, second] = screen.getAllByRole('checkbox', { name: 'Верный' }) as HTMLInputElement[]
    await user.click(second!)
    await user.click(first!)
    expect([first!.checked, second!.checked]).toEqual([true, false])
    await waitFor(() => expect(screen.queryByText('Отметьте правильный вариант')).toBeNull())

    await user.click(screen.getByRole('button', { name: 'Создать' }))
    await waitFor(() => expect(onSaved).toHaveBeenCalled())
    expect(send.mock.calls[0]![0]).toMatchObject({
      topic_id: 7,
      type: 'single',
      weight: 1,
      software_id: null,
      version_from_id: null,
      options: [
        { text: 'Отпуск', is_correct: true },
        { text: 'Приказ', is_correct: false },
      ],
    })
  })

  it('не даёт убрать вариант, когда их два, и добавляет не больше десяти (FR-Q-1)', async () => {
    const { user } = setup()
    expect((screen.getByRole('button', { name: 'Убрать вариант 1' }) as HTMLButtonElement).disabled).toBe(true)
    const add = screen.getByRole('button', { name: 'Добавить вариант' }) as HTMLButtonElement
    for (let i = 0; i < 8; i++) await user.click(add)
    expect(add.disabled).toBe(true)
    expect(screen.getByLabelText('Вариант 10')).toBeTruthy()
  })
})
