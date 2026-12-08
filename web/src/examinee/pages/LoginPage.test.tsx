import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../i18n'
import { LoginPage } from './LoginPage'

function renderLogin() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <LoginPage />
      </I18nProvider>
    </QueryClientProvider>,
  )
}

describe('вход тестируемого', () => {
  it('переключает язык интерфейса и запоминает выбор (FR-LANG-8)', async () => {
    const user = userEvent.setup()
    renderLogin()
    expect(screen.getByRole('heading').textContent).toBe('Вход для тестирования')
    await user.click(screen.getByRole('button', { name: 'ҚАЗ' }))
    expect(screen.getByRole('heading').textContent).toBe('Тесттерге кіру')
    expect(screen.getByRole('button', { name: 'ҚАЗ' }).getAttribute('aria-pressed')).toBe('true')
    expect(localStorage.getItem('fs_lang')).toBe('kk')
    expect(document.documentElement.lang).toBe('kk')
  })

  it('пустая форма — ошибки полей на выбранном языке', async () => {
    const user = userEvent.setup()
    renderLogin()
    await user.click(screen.getByRole('button', { name: 'ҚАЗ' }))
    await user.click(screen.getByRole('button', { name: 'Кіру' }))
    expect(await screen.findAllByText('Міндетті өріс')).toHaveLength(2)
  })

  it('неверный пароль — текст по коду ошибки, запрос несёт заголовок CSRF', async () => {
    const api = mockApi(() => ({ status: 401, body: { code: 'invalid_credentials', message: 'Неверный логин или пароль' } }))
    const user = userEvent.setup()
    renderLogin()
    await user.click(screen.getByRole('button', { name: 'ҚАЗ' }))
    await user.type(screen.getByLabelText('Логин'), 'ivanov')
    await user.type(screen.getByLabelText('Құпиясөз'), 'secret-password')
    await user.click(screen.getByRole('button', { name: 'Кіру' }))
    expect((await screen.findByRole('alert')).textContent).toBe('Логин немесе құпиясөз қате')
    const req = api.mock.calls[0]![0] as Request
    expect(req.url).toMatch(/\/api\/v1\/auth\/login$/)
    expect(req.headers.get('X-Requested-With')).toBe('fetch')
    expect(await req.json()).toEqual({ login: 'ivanov', password: 'secret-password' })
  })
})
