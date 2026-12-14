import { expect, test as setup } from '@playwright/test'

import { admin, adminState } from './env'

// Первый вход администратора: пароль из INITIAL_ADMIN_PASSWORD нужно сменить (FR-AU-8).
// Сессия сохраняется в файл, остальные сценарии начинают с неё.
setup('первый вход администратора со сменой пароля', async ({ page }) => {
  await page.goto('/admin/')
  await page.getByRole('textbox', { name: 'Логин или e-mail', exact: true }).fill(admin.login)
  await page.getByRole('textbox', { name: 'Пароль', exact: true }).fill(admin.password)
  await page.getByRole('button', { name: 'Войти' }).click()

  await expect(page.getByText('Пароль задал администратор. Чтобы продолжить, придумайте свой.')).toBeVisible()
  await page.getByRole('textbox', { name: 'Текущий пароль', exact: true }).fill(admin.password)
  await page.getByRole('textbox', { name: 'Новый пароль', exact: true }).fill(admin.newPassword)
  await page.getByRole('textbox', { name: 'Повторите новый пароль', exact: true }).fill(admin.newPassword)
  await page.getByRole('button', { name: 'Сменить пароль' }).click()
  await expect(page.getByText(admin.name).first()).toBeVisible()

  await page.context().storageState({ path: adminState })
})
