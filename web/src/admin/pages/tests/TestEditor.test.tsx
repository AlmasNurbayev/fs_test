import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { TestEditor } from './TestEditor'
import { emptyTest } from './testForm'

function setup(locked: boolean, tab: 'main' | 'questions' = 'main', certificateSwitch?: React.ReactNode) {
  mockApi(() => ({ status: 200, body: { items: [], total: 0 } }))
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <TestEditor
          projectId={1}
          clientId={1}
          defaults={{ ...emptyTest, name: 'Отпуска' }}
          submitLabel="Сохранить"
          locked={locked}
          certificateSwitch={certificateSwitch}
          send={() => Promise.reject(new Error('не должно вызываться'))}
          onSaved={() => undefined}
          tab={tab}
          onTabChange={() => undefined}
        />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return userEvent.setup()
}

describe('редактор тестирования', () => {
  it('у назначавшегося тестирования поля только для просмотра (FR-T-14)', () => {
    setup(true)
    expect(screen.getByLabelText('Название (рус)').matches(':disabled')).toBe(true)
    expect(screen.getByLabelText(/^Число попыток/).matches(':disabled')).toBe(true)
    expect(screen.queryByRole('button', { name: 'Сохранить' })).toBeNull()
    expect(screen.getByText('Тестирование уже назначалось: изменить его нельзя.')).toBeTruthy()
    // Вкладки остаются рабочими.
    expect(screen.getByRole('tab', { name: 'Вопросы' }).matches(':disabled')).toBe(false)
  })

  // React Aria не учитывает <fieldset disabled>: без ReadOnly переключатели и кнопки нажимались.
  it('у назначавшегося на вкладке вопросов недоступны переключатели, флажки и кнопки (FR-T-14)', () => {
    setup(true, 'questions')
    const off = (el: HTMLElement) => (el.closest('[data-rac]') ?? el).hasAttribute('data-disabled')
    expect(off(screen.getByRole('radio', { name: 'Список конкретных вопросов' }).closest('label') as HTMLElement)).toBe(true)
    expect(off(screen.getByRole('checkbox', { name: 'Казахский' }).closest('label') as HTMLElement)).toBe(true)
    expect(screen.getByRole('button', { name: 'Добавить тему' }).hasAttribute('data-disabled')).toBe(true)
  })

  it('у назначавшегося выдача сертификатов — один рабочий переключатель вместо поля формы (решение 130)', () => {
    setup(true, 'main', <button type="button">рабочий переключатель</button>)
    expect(screen.queryByRole('switch', { name: 'Выдавать сертификат сдавшим' })).toBeNull()
    const working = screen.getByRole('button', { name: 'рабочий переключатель' })
    expect(working.closest('fieldset')).toBeNull()
  })

  it('у ещё не назначавшегося поля доступны', () => {
    setup(false)
    expect(screen.getByLabelText('Название (рус)').matches(':disabled')).toBe(false)
    expect(screen.getByRole('button', { name: 'Сохранить' })).toBeTruthy()
  })
})
