import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { GenerateModal } from './GenerateModal'

afterEach(() => vi.restoreAllMocks())

describe('GenerateModal', () => {
  it('пароли после генерации скачиваются файлом CSV, собранным в браузере (FR-CL-7, решение 121)', async () => {
    const requests: string[] = []
    mockApi(async (req) => {
      requests.push(`${req.method} ${new URL(req.url).pathname}`)
      return {
        status: 201,
        body: {
          items: [{ examinee: { id: 1, full_name: 'Иванов Иван', login: 'ivanov.i' }, password: 'Ab3kPq9xZr' }],
        },
      }
    })
    const blobs: Blob[] = []
    URL.createObjectURL = (b: Blob | MediaSource) => {
      blobs.push(b as Blob)
      return 'blob:passwords'
    }
    URL.revokeObjectURL = () => {}
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    render(
      <QueryClientProvider client={createQueryClient()}>
        <I18nProvider>
          <GenerateModal clientId={3} onClose={() => {}} />
        </I18nProvider>
      </QueryClientProvider>,
    )
    const user = userEvent.setup()
    await user.type(screen.getByRole('textbox', { name: /^Сотрудники/ }), 'Иванов Иван')
    await user.click(screen.getByRole('button', { name: 'Создать' }))
    await user.click(await screen.findByRole('button', { name: 'Скачать пароли (CSV)' }))

    expect(click).toHaveBeenCalledOnce()
    expect(blobs).toHaveLength(1)
    const [file] = blobs as [Blob]
    const bytes = new Uint8Array(await file.arrayBuffer())
    expect([...bytes.slice(0, 3)]).toEqual([0xef, 0xbb, 0xbf]) // метка UTF-8 для Excel
    expect(await file.text()).toBe('"ФИО";"Логин";"Пароль"\r\n"Иванов Иван";"ivanov.i";"Ab3kPq9xZr"\r\n')
    // Файл не запрашивается у сервера: был только запрос генерации.
    expect(requests).toEqual(['POST /api/v1/clients/3/examinees/generate'])
  })
})
