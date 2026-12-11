import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import SettingsPage from './SettingsPage'

const logo = { id: 7, owner_client_id: null, mime: 'image/png', size_bytes: 100, width: 10, height: 10 }

function setup(withLogo: boolean, logoReply?: { status: number; body: unknown }) {
  const sent: { method: string; path: string; body: unknown }[] = []
  let state = { name: 'ТОО «Әлем»', requisites: 'БИН 1', logo: withLogo ? logo : null }
  mockApi(async (req) => {
    const path = new URL(req.url).pathname.replace('/api/v1', '')
    if (path === '/settings/certificates') {
      if (req.method === 'PUT') {
        const body = (await req.json()) as { number_format: string }
        sent.push({ method: req.method, path, body })
        if (!body.number_format.includes('{year}'))
          return { status: 422, body: { code: 'validation_failed', message: '', details: { fields: { number_format: 'invalid' } } } }
        return { status: 200, body: { number_format: body.number_format, example: 'ЦС-2026-0123' } }
      }
      return { status: 200, body: { number_format: '{year}-{seq:06}', example: '2026-000123' } }
    }
    if (req.method === 'PUT' && path === '/settings/organizer') {
      const body = (await req.json()) as { name: string; requisites: string }
      sent.push({ method: req.method, path, body })
      state = { ...state, ...body }
    } else if (req.method === 'PUT' && path === '/settings/organizer/logo') {
      sent.push({ method: req.method, path, body: null })
      if (logoReply) return logoReply
      state = { ...state, logo }
    } else if (req.method === 'DELETE') {
      sent.push({ method: req.method, path, body: null })
      state = { ...state, logo: null }
    }
    return { status: 200, body: state }
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <SettingsPage />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return sent
}

describe('SettingsPage (FR-RE-7)', () => {
  it('сохраняет название и реквизиты, ссылка на образец PDF', async () => {
    const sent = setup(false)
    const name = await screen.findByRole('textbox', { name: /^Название организатора/ })
    expect((name as HTMLInputElement).value).toBe('ТОО «Әлем»')
    expect(screen.getByText('Логотип не загружен: PDF выводятся без него.')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Образец PDF' }).getAttribute('href')).toBe('/api/v1/settings/organizer/sample')
    const user = userEvent.setup()
    await user.clear(name)
    await user.type(name, 'ТОО «Новое»')
    await user.click(screen.getAllByRole('button', { name: 'Сохранить' })[0]!)
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]?.body).toEqual({ name: 'ТОО «Новое»', requisites: 'БИН 1' })
  })

  it('логотип показывается, отказ сервера по формату — понятным текстом', async () => {
    setup(true, { status: 422, body: { code: 'validation_failed', message: '', details: { fields: { file: 'logo_format' } } } })
    const img = await screen.findByRole('img', { name: 'Логотип организатора' })
    expect(img.getAttribute('src')).toBe('/api/v1/settings/organizer/logo?v=7')
    expect(screen.getByRole('button', { name: 'Убрать логотип' })).toBeTruthy()
    const input = document.querySelector('input[type="file"]') as HTMLInputElement
    const user = userEvent.setup({ applyAccept: false })
    await user.upload(input, new File(['GIF89a'], 'logo.gif', { type: 'image/gif' }))
    expect(await screen.findByText('Логотип — только PNG или JPEG')).toBeTruthy()
  })

  it('загрузка логотипа не стирает несохранённые название и реквизиты', async () => {
    const sent = setup(false)
    const name = await screen.findByRole('textbox', { name: /^Название организатора/ })
    const requisites = screen.getByRole('textbox', { name: /^Реквизиты/ })
    const user = userEvent.setup()
    await user.clear(name)
    await user.type(name, 'ТОО «Не сохранено»')
    await user.type(requisites, '\nАлматы')
    const input = document.querySelector('input[type="file"]') as HTMLInputElement
    await user.upload(input, new File(['png'], 'logo.png', { type: 'image/png' }))
    expect(await screen.findByRole('img', { name: 'Логотип организатора' })).toBeTruthy()
    expect(sent.map((r) => r.path)).toEqual(['/settings/organizer/logo'])
    expect((name as HTMLInputElement).value).toBe('ТОО «Не сохранено»')
    expect((requisites as HTMLTextAreaElement).value).toBe('БИН 1\nАлматы')
  })

  it('формат номера сертификата: пример, отказ — понятным текстом (FR-RE-6)', async () => {
    const sent = setup(false)
    const field = await screen.findByRole('textbox', { name: /^Формат номера/ })
    expect((field as HTMLInputElement).value).toBe('{year}-{seq:06}')
    expect(screen.getByText('Пример: 2026-000123')).toBeTruthy()
    const user = userEvent.setup()
    await user.clear(field)
    await user.type(field, 'ЦС-{{seq}')
    await user.click(screen.getAllByRole('button', { name: 'Сохранить' })[1]!)
    expect(await screen.findByText(/Нужны ровно одна/)).toBeTruthy()
    await user.clear(field)
    await user.type(field, 'ЦС-{{year}-{{seq:04}')
    await user.click(screen.getAllByRole('button', { name: 'Сохранить' })[1]!)
    expect(await screen.findByText('Пример: ЦС-2026-0123')).toBeTruthy()
    expect(sent.filter((r) => r.path === '/settings/certificates').map((r) => r.body)).toEqual([
      { number_format: 'ЦС-{seq}' },
      { number_format: 'ЦС-{year}-{seq:04}' },
    ])
  })
})
