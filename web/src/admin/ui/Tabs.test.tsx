import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { Tabs } from './Tabs'

describe('Tabs', () => {
  it('ввод не теряется при переключении вкладок, неактивная панель недоступна', async () => {
    const user = userEvent.setup()
    render(
      <Tabs
        label="Разделы"
        items={[
          { id: 'main', title: 'Основные данные', content: <input aria-label="Название" /> },
          { id: 'other', title: 'Подтемы', content: <p>список</p> },
        ]}
      />,
    )
    await user.type(screen.getByLabelText('Название'), 'черновик')
    await user.click(screen.getByRole('tab', { name: 'Подтемы' }))
    expect(screen.getByLabelText('Название').closest('.ui-tabs__panel')?.hasAttribute('data-inert')).toBe(true)
    await user.click(screen.getByRole('tab', { name: 'Основные данные' }))
    expect((screen.getByLabelText('Название') as HTMLInputElement).value).toBe('черновик')
  })
})
