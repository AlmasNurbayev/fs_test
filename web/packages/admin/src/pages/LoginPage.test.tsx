import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@fs/shared/session'
import { mockApi } from '@fs/shared/testing'

import { I18nProvider } from '../i18n'
import { LoginPage } from './LoginPage'

describe('вход в админку', () => {
  it('блокировка входа — текст с Retry-After (FR-AU-4)', async () => {
    mockApi(() => ({ status: 429, headers: { 'Retry-After': '120' }, body: { code: 'login_locked', message: 'x' } }))
    const user = userEvent.setup()
    render(
      <QueryClientProvider client={createQueryClient()}>
        <I18nProvider>
          <LoginPage />
        </I18nProvider>
      </QueryClientProvider>,
    )
    await user.type(screen.getByLabelText(/Логин или e-mail/), 'admin')
    await user.type(screen.getByLabelText(/^Пароль/), 'wrong-password')
    await user.click(screen.getByRole('button', { name: 'Войти' }))
    expect(await screen.findByText('Слишком много неудачных попыток. Повторите через 120 с.')).toBeTruthy()
  })
})
