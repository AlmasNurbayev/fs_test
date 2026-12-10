import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { TestAssignments } from './AssignmentsPage'

function setup(canAssign: boolean) {
  window.history.pushState(null, '', '/tests/5?tab=assignments')
  mockApi((req) =>
    new URL(req.url).pathname.endsWith('/me')
      ? { status: 200, body: { id: 1, permissions: ['assignments.manage'] } }
      : { status: 200, body: { items: [], total: 0 } },
  )
  render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>
        <TestAssignments testId={5} canAssign={canAssign} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return userEvent.setup()
}

describe('назначения во вкладке тестирования (решение 117)', () => {
  it('кнопка «Новое назначение» открывает форму с этим тестированием', async () => {
    const user = setup(true)
    await user.click(await screen.findByRole('button', { name: 'Новое назначение' }))
    expect(window.location.pathname + window.location.search).toBe('/assignments/new?test=5')
  })

  it('когда назначать нельзя, кнопки нет', async () => {
    setup(false)
    expect(await screen.findByText('Назначений нет')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Новое назначение' })).toBeNull()
  })
})
