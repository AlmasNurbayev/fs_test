import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Router } from 'wouter'
import { memoryLocation } from 'wouter/memory-location'

import type { Me } from '@shared/api'
import { createQueryClient } from '@shared/session'

import { I18nProvider } from '../i18n'
import { AppLayout } from './AppLayout'

function setup(permissions: string[], path = '/', client = createQueryClient()) {
  const me = { id: 1, full_name: 'Иванов Иван', permissions } as unknown as Me
  render(
    <QueryClientProvider client={client}>
      <I18nProvider>
        <Router hook={memoryLocation({ path }).hook}>
          <AppLayout me={me}>—</AppLayout>
        </Router>
      </I18nProvider>
    </QueryClientProvider>,
  )
}

const group = (name: string) => within(screen.getByRole('region', { name }))
const names = (name: string) => group(name).getAllByRole('link').map((a) => a.textContent)

describe('меню админки по группам (этап 8)', () => {
  it('тестирования, назначения, результаты и сертификаты — в группе «Тестирования»', () => {
    setup(['tests.manage', 'assignments.manage', 'reports.personal', 'reports.certificate', 'questions.manage', 'users.manage'])
    expect(names('Тестирования')).toEqual(['Тестирования', 'Назначения', 'Результаты', 'Сертификаты'])
    expect(names('Банк вопросов')).toEqual(['Темы', 'Вопросы', 'Импорт', 'ПО и версии'])
    expect(names('Администрирование')).toEqual(['Пользователи'])
    expect(screen.getByRole('link', { name: 'Главная' })).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Профиль и сессии' })).toBeTruthy()
  })

  it('группа без доступных разделов не показывается', () => {
    setup(['reports.personal'])
    expect(names('Тестирования')).toEqual(['Результаты'])
    expect(screen.queryByRole('region', { name: 'Администрирование' })).toBeNull()
    expect(screen.queryByRole('region', { name: 'Банк вопросов' })).toBeNull()
  })

  it('подсвечен самый точный раздел: на импорте — «Импорт», а не «Вопросы»', () => {
    setup(['questions.manage'], '/questions/import')
    expect(group('Банк вопросов').getByRole('link', { name: 'Импорт' }).getAttribute('aria-current')).toBe('page')
    expect(group('Банк вопросов').getByRole('link', { name: 'Вопросы' }).getAttribute('aria-current')).toBeNull()
  })

  it('в шапке — логотип организатора из настроек (FR-RE-7)', () => {
    setup([])
    expect(document.querySelector('.fs-brand__logo')?.getAttribute('src')).toBe('/api/v1/settings/organizer/logo')
  })

  it('логотип из кеша настроек: новый — с версией, без логотипа — картинки нет', () => {
    const client = createQueryClient()
    client.setQueryData(['settings', 'organizer'], { name: 'ТОО', requisites: '', logo: { id: 7 } })
    setup([], '/', client)
    expect(document.querySelector('.fs-brand__logo')?.getAttribute('src')).toBe('/api/v1/settings/organizer/logo?v=7')
  })

  it('без логотипа в настройках картинки нет', () => {
    const client = createQueryClient()
    client.setQueryData(['settings', 'organizer'], { name: 'ТОО', requisites: '', logo: null })
    setup([], '/', client)
    expect(document.querySelector('.fs-brand__logo')).toBeNull()
  })
})
