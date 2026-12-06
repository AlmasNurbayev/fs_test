import { act, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { errorText, fieldText } from './errors'
import { createI18n, interpolate } from './index'

const ru = { 'hello': 'Привет, {name}', 'only.ru': 'Только по-русски' }
// В казахском словаре нет ключа only.ru — так проверяется запасной русский текст.
const kk = { 'hello': 'Сәлем, {name}' } as unknown as typeof ru
const { I18nProvider, useI18n } = createI18n({ ru, kk }, 'ru')

function Probe() {
  const { t, setLang } = useI18n()
  return (
    <button type="button" onClick={() => setLang('kk')}>
      {t('hello', { name: 'Алмас' })} / {t('only.ru')}
    </button>
  )
}

describe('i18n', () => {
  it('подставляет переменные и оставляет неизвестные', () => {
    expect(interpolate('{a} и {b}', { a: 1 })).toBe('1 и {b}')
  })

  it('переключает язык, недостающий ключ берёт из основного словаря', () => {
    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    )
    expect(screen.getByRole('button').textContent).toBe('Привет, Алмас / Только по-русски')
    act(() => screen.getByRole('button').click())
    expect(screen.getByRole('button').textContent).toBe('Сәлем, Алмас / Только по-русски')
  })

  it('текст ошибки по коду, иначе message сервера', () => {
    const dict: Record<string, string> = { 'error.login_locked': 'Ждите {seconds} с', 'field.too_short': 'Не короче {min}' }
    const tryT = (k: string, v?: Record<string, string | number>) => (k in dict ? interpolate(dict[k]!, v) : undefined)
    expect(errorText({ code: 'login_locked', message: 'x', retryAfter: 30 }, tryT)).toBe('Ждите 30 с')
    expect(errorText({ code: 'new_code', message: 'С сервера', retryAfter: null }, tryT)).toBe('С сервера')
    expect(fieldText('too_short', tryT, { min: 10 })).toBe('Не короче 10')
    expect(fieldText('field.too_short', tryT, { min: 12 })).toBe('Не короче 12')
    expect(fieldText('odd', tryT)).toBe('odd')
  })
})
