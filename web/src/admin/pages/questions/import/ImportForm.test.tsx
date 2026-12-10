import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../../i18n'
import { ImportForm } from './ImportForm'

function setup() {
  const sent: string[][] = []
  mockApi(async (req) => {
    if (req.method === 'POST') {
      // Имена частей multipart по порядку: formData() в jsdom тело с файлом не разбирает.
      const text = await req.text()
      sent.push([...text.matchAll(/; name="([^"]+)"/g)].map((m) => m[1] ?? ""))
      return { status: 201, body: { id: 9 } }
    }
    return { status: 200, body: { items: [], total: 0 } }
  })
  const onUploaded = vi.fn<(id: number) => void>()
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <ImportForm onUploaded={onUploaded} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { user: userEvent.setup(), sent, onUploaded }
}

describe('форма импорта', () => {
  it('для новых вопросов спрашивает правообладателя', () => {
    setup()
    expect(screen.getByText('Авторские права на вопросы принадлежат клиенту')).toBeTruthy()
  })

  it('«обновить существующие» — без владельца, темы и ПО, отправляет только режим и файл (решение 113)', async () => {
    const { user, sent, onUploaded } = setup()
    await user.click(screen.getByRole('radio', { name: 'Обновить существующие' }))
    expect(screen.queryByText('Авторские права на вопросы принадлежат клиенту')).toBeNull()
    expect(screen.queryByText('ПО')).toBeNull()
    expect(screen.getByText(/Владелец, тема, ПО и версии у вопросов не меняются/)).toBeTruthy()

    const input = document.querySelector<HTMLInputElement>('input[type="file"]')
    if (!input) throw new Error('нет поля файла')
    await user.upload(input, new File(['x'], 'выгрузка.zip'))
    await user.click(screen.getByRole('button', { name: 'Проверить файл' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    await waitFor(() => expect(onUploaded).toHaveBeenCalledWith(9))
    expect(sent).toEqual([['mode', 'file']])
  })
})
