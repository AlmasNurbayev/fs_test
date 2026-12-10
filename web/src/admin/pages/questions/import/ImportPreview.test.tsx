import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { Router } from 'wouter'
import { memoryLocation } from 'wouter/memory-location'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { AriaRouter } from '../../../AriaRouter'
import { I18nProvider } from '../../../i18n'
import type { ImportPreview, ImportRow } from './importUtils'
import { ImportPreviewView } from './ImportPreview'

const row = (line: number, action: ImportRow['action'], problems: ImportRow['problems'] = []): ImportRow => ({
  line,
  action,
  question_id: null,
  text: `Вопрос ${line}`,
  type: 'single',
  options_count: 2,
  problems,
})

const preview: ImportPreview = {
  id: 7,
  status: 'preview',
  mode: 'add',
  owner_client_id: null,
  owner_name: null,
  topic_id: 3,
  topic_name: 'Отпуска',
  software_id: null,
  software_name: null,
  version_from_id: null,
  version_to_id: null,
  file_name: 'вопросы.xlsx',
  file_size: 2048,
  created_count: 0,
  updated_count: 0,
  skipped_count: 0,
  error_count: 1,
  uploaded_by: 1,
  uploaded_by_name: 'Админ',
  created_at: '2026-12-09T10:00:00Z',
  committed_at: null,
  summary: { create: 2, update: 0, unchanged: 0, skip: 0, errors: 1, warnings: 0 },
  file_problems: [],
  rows: [row(2, 'create'), row(3, 'create', [{ row: 3, column: 'Вопрос', code: 'any_language' }]), row(4, 'create')],
}

function setup(onDone = vi.fn<(committed: boolean) => void>()) {
  const sent: { url: URL; body: unknown }[] = []
  mockApi(async (req) => {
    const url = new URL(req.url)
    sent.push({ url, body: req.method === 'POST' ? await req.json() : undefined })
    return {
      status: 200,
      body: { ...preview, status: 'committed', created_count: 2, updated_count: 0, skipped_count: 1 },
    }
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <Router hook={memoryLocation({ path: '/questions/import' }).hook}>
          <AriaRouter>
            <ImportPreviewView preview={preview} onDone={onDone} />
          </AriaRouter>
        </Router>
      </I18nProvider>
    </QueryClientProvider>,
  )
  return { sent, onDone }
}

describe('ImportPreviewView', () => {
  it('по умолчанию отмечены строки без ошибок, и загрузка сразу доступна', async () => {
    const user = userEvent.setup()
    const { sent, onDone } = setup()
    expect(screen.getByText('Будет создано: 2, обновлено: 0, пропущено: 1.')).toBeTruthy()
    expect(screen.getByText(/Вопрос: Заполните вопрос на русском или казахском/)).toBeTruthy()
    const boxes = screen.getAllByRole('checkbox') as HTMLInputElement[]
    expect(boxes.map((b) => b.checked)).toEqual([true, false, true])

    await user.click(screen.getByRole('button', { name: 'Загрузить (2)' }))
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(true))
    // На сервер уходят номера неотмеченных строк.
    expect(sent.find((r) => r.url.pathname.endsWith('/imports/7/commit'))?.body).toEqual({ excluded_rows: [3] })
  })

  it('строку с ошибкой отметить нельзя', async () => {
    const user = userEvent.setup()
    setup()
    const bad = screen.getByRole('checkbox', { name: 'Загрузить строку 3' }) as HTMLInputElement
    expect(bad.disabled).toBe(true)
    expect(screen.getByText('Строк с ошибками: 1 — они не загрузятся')).toBeTruthy()
    await user.click(bad)
    expect(screen.getByText('Будет создано: 2, обновлено: 0, пропущено: 1.')).toBeTruthy()
  })

  it('«Снять выделение» и «Выделить все» отмечают все доступные строки или ни одной', async () => {
    const user = userEvent.setup()
    setup()
    await user.click(screen.getByRole('button', { name: 'Снять выделение' }))
    expect(screen.getByText('Будет создано: 0, обновлено: 0, пропущено: 3.')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Загрузить (0)' }).matches(':disabled')).toBe(true)

    await user.click(screen.getByRole('button', { name: 'Выделить все' }))
    expect(screen.getByText('Будет создано: 2, обновлено: 0, пропущено: 1.')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Загрузить (2)' }).matches(':disabled')).toBe(false)
  })

  it('«Только строки с проблемами» скрывает чистые строки', async () => {
    const user = userEvent.setup()
    setup()
    expect(screen.getAllByRole('row')).toHaveLength(4) // шапка и три строки
    await user.click(screen.getByRole('switch', { name: 'Только строки с проблемами' }))
    expect(screen.getAllByRole('row')).toHaveLength(2)
  })
})
