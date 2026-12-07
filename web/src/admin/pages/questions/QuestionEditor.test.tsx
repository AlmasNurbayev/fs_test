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

function setup(handler: Parameters<typeof mockApi>[0] = () => ({ status: 200, body: { items: [], total: 0 } })) {
  const calls: Request[] = []
  mockApi((req) => {
    calls.push(req)
    return handler(req)
  })
  const send = vi.fn<(body: QuestionBody) => Promise<Question>>().mockResolvedValue({ id: 1 } as Question)
  const onSaved = vi.fn<(q: Question) => void>()
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <QuestionEditor ownerClientId={null} defaults={emptyQuestion(7)} submitLabel="Создать" send={send} onSaved={onSaved} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), send, onSaved, calls }
}

describe('форма вопроса', () => {
  it('требует каждый начатый язык целиком и хотя бы один из них (FR-LANG-2)', async () => {
    const { user, send } = setup()
    await user.click(screen.getByRole('button', { name: 'Создать' }))
    expect(await screen.findByText('Заполните вопрос на русском или казахском')).toBeTruthy()

    await user.type(screen.getByLabelText('Вариант 1 (каз)'), 'Бұйрық')
    expect(await screen.findByText('Заполните и текст вопроса на этом языке')).toBeTruthy()
    expect(screen.getByText('Заполните все варианты на казахском')).toBeTruthy()
    expect(screen.queryByText('Заполните вопрос на русском или казахском')).toBeNull()
    expect(send).not.toHaveBeenCalled()
  })

  it('создаёт вопрос только на казахском с пояснением на русском (FR-LANG-1)', async () => {
    const { user, send } = setup()
    await user.type(screen.getByLabelText('Текст вопроса (каз)'), 'Демалыс немен рәсімделеді?')
    await user.type(screen.getByLabelText('Вариант 1 (каз)'), 'Бұйрық')
    await user.type(screen.getByLabelText('Вариант 2 (каз)'), 'Хат')
    await user.type(screen.getByLabelText('Пояснение к правильному ответу (рус)'), 'Приказом')
    await user.click(screen.getAllByRole('checkbox', { name: 'Верный' })[0]!)
    await user.click(screen.getByRole('button', { name: 'Создать' }))
    await waitFor(() => expect(send).toHaveBeenCalled())
    expect(send.mock.calls[0]![0]).toMatchObject({
      text: null,
      text_kk: 'Демалыс немен рәсімделеді?',
      explanation: 'Приказом',
      explanation_kk: null,
      options: [
        { text: null, text_kk: 'Бұйрық' },
        { text: null, text_kk: 'Хат' },
      ],
    })
  })

  it('загружает картинки владельца и объясняет отказ (FR-IMG-1, FR-IMG-4)', async () => {
    const { user, send, calls } = setup((req) => {
      if (!req.url.includes('/images')) return { status: 200, body: { items: [], total: 0 } }
      return calls.filter((c) => c.url.includes('/images')).length === 1
        ? { status: 201, body: { id: 5, owner_client_id: null, mime: 'image/png', size_bytes: 3, width: 1, height: 1 } }
        : { status: 422, body: { code: 'validation_failed', message: '', details: { fields: { file: 'not_image' } } } }
    })
    const file = (name: string) => new File(['abc'], name, { type: 'image/png' })
    const input = document.querySelector<HTMLInputElement>('input[type="file"]')!
    await user.upload(input, [file('схема.png'), file('подделка.png')])

    expect(await screen.findByRole('img', { name: 'Картинка 1' })).toHaveProperty('src', expect.stringContaining('/api/v1/images/5'))
    expect(await screen.findByText(/Файл «подделка.png» не добавлен. Это не картинка/)).toBeTruthy()
    expect(calls.find((c) => c.url.includes('/images'))!.url).toContain('owner=org')

    await user.type(screen.getByLabelText('Текст вопроса (рус)'), 'Что на схеме?')
    await user.type(screen.getByLabelText('Вариант 1 (рус)'), 'Отпуск')
    await user.type(screen.getByLabelText('Вариант 2 (рус)'), 'Приказ')
    await user.click(screen.getAllByRole('checkbox', { name: 'Верный' })[0]!)
    await user.click(screen.getByRole('button', { name: 'Создать' }))
    await waitFor(() => expect(send).toHaveBeenCalled())
    expect(send.mock.calls[0]![0].image_ids).toEqual([5])
  })

  it('проверяет варианты и отправляет один правильный ответ (FR-Q-2, FR-Q-4)', async () => {
    const { user, send, onSaved } = setup()
    await user.type(screen.getByLabelText('Текст вопроса (рус)'), 'Каким документом оформляется отпуск?')
    await user.type(screen.getByLabelText('Вариант 1 (рус)'), 'Отпуск')
    await user.type(screen.getByLabelText('Вариант 2 (рус)'), 'Приказ')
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
    expect(screen.getByLabelText('Вариант 10 (рус)')).toBeTruthy()
  })
})
