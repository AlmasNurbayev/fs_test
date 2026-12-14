import { expect, type APIRequestContext, type Locator, type Page } from '@playwright/test'

/** Суффикс имён: сценарии не чистят базу и не мешают друг другу при повторе. */
export const tag = Date.now().toString(36)

/**
 * Запрос к API от имени сессии страницы — для данных, которые сценарий не проверяет
 * (клиент, сотрудники, проект, тема). Изменяющим запросам нужна защита от CSRF (NFR-S-5).
 */
export async function apiCall<T>(request: APIRequestContext, method: 'GET' | 'POST', path: string, data?: unknown): Promise<T> {
  const origin = `http://localhost:${process.env.E2E_WEB_PORT ?? '4174'}`
  const res = await request.fetch(`/api/v1${path}`, {
    method,
    data,
    headers: method === 'GET' ? {} : { 'X-Requested-With': 'fetch', Origin: origin },
  })
  expect(res.ok(), `${method} ${path}: ${res.status()} ${await res.text()}`).toBeTruthy()
  return (await res.json()) as T
}

/**
 * Выбор в Select админки (React Aria): у кнопки поля имя «значение подпись», поэтому она
 * ищется по подписи в конце имени; затем вариант в списке.
 */
export async function choose(page: Page, label: string, option: string | RegExp) {
  const escaped = label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  await page.getByRole('button', { name: new RegExp(`(^|\\s)${escaped}$`) }).click()
  await page.getByRole('option', { name: option }).click()
}

/** Поле ввода админки по подписи: подпись может нести звёздочку обязательного поля. */
export function field(page: Page | Locator, label: string): Locator {
  return page.getByRole('textbox', { name: new RegExp(`^${label}`) })
}

/**
 * Переключатель или флажок админки (React Aria): сам input визуально скрыт, нажимается
 * его подпись, как это делает пользователь.
 */
export async function tick(page: Page, role: 'radio' | 'checkbox', name: string) {
  const input = page.getByRole(role, { name, exact: true })
  await page.locator('label').filter({ has: input }).click()
  await expect(input).toBeChecked()
}
