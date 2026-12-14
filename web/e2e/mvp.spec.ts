import { expect, test, type Browser, type Page } from '@playwright/test'

import { adminState } from './env'
import { apiCall, choose, field, tag, tick } from './helpers'

// Сквозной сценарий MVP (этап 8): импорт → тестирование → назначение → прохождение → отчёт →
// протокол. Шаги идут по порядку и передают друг другу данные; клиент, сотрудники, проект и тема
// заводятся через API — их экраны покрыты компонентными тестами.

type Person = { id: number; login: string; password: string; name: string }

const names = {
  client: `ТОО «E2E ${tag}»`,
  project: `Внедрение ЗУП ${tag}`,
  topic: `E2E тема ${tag}`,
  test: `Кадровый учёт ${tag}`,
  testKk: `Кадрлық есеп ${tag}`,
  group: `Группа ${tag}`,
}
const state: { projectId?: number; testId?: number; link?: string; byLink?: Person; byPassword?: Person } = {}

test.describe.serial('MVP: от импорта до протокола', () => {
  test.beforeAll(async ({ browser }, info) => {
    const page = await adminPage(browser, info.project.use.baseURL)
    const request = page.request
    const client = await apiCall<{ id: number }>(request, 'POST', '/clients', { code: `e2e${tag}`, name: names.client })
    const project = await apiCall<{ id: number }>(request, 'POST', '/projects', { client_id: client.id, name: names.project })
    state.projectId = project.id
    await apiCall(request, 'POST', '/topics', { name: names.topic })
    const generated = await apiCall<{ items: { examinee: { id: number; login: string; full_name: string }; password: string }[] }>(
      request, 'POST', `/clients/${client.id}/examinees/generate`,
      { people: [{ full_name: `Абаева Алия ${tag}` }, { full_name: `Бекова Дана ${tag}` }], position: 'Бухгалтер' },
    )
    const [a, b] = generated.items.map((x) => ({ id: x.examinee.id, login: x.examinee.login, password: x.password, name: x.examinee.full_name }))
    state.byLink = a
    state.byPassword = b
    await page.context().close()
  })

  test('импорт вопросов из ZIP с картинкой', async ({ page }) => {
    const file = process.env.E2E_IMPORT_FILE
    expect(file, 'E2E_IMPORT_FILE задаёт scripts/e2e.sh').toBeTruthy()
    await page.goto('/admin/questions/import')
    await tick(page, 'radio', 'Нет, это библиотека организатора')
    await choose(page, 'Тема', names.topic)
    await page.locator('input[type="file"]').setInputFiles(file ?? '')
    await page.getByRole('button', { name: 'Проверить файл' }).click()

    await expect(page.getByText('Будет создано: 3, обновлено: 0, пропущено: 0.')).toBeVisible()
    await page.getByRole('button', { name: 'Загрузить (3)' }).click()
    await expect(page.getByText('Импорт завершён: создано 3, обновлено 0, пропущено 0')).toBeVisible()
  })

  test('тестирование на двух языках по теме импорта', async ({ page }) => {
    await page.goto(`/admin/tests/new?project=${state.projectId}`)
    await field(page, 'Название \\(рус\\)').fill(names.test)
    await field(page, 'Название \\(каз\\)').fill(names.testKk)
    await choose(page, 'Что видит тестируемый после завершения', 'Итог и разбор ошибок')
    await page.getByRole('tab', { name: 'Вопросы' }).click()
    await choose(page, 'Тема', names.topic)
    await field(page, 'Сколько взять').fill('3')
    await tick(page, 'checkbox', 'Казахский')
    await page.getByRole('button', { name: 'Создать' }).click()

    await expect(page).toHaveURL(/\/admin\/tests\/\d+/)
    state.testId = Number(/\/tests\/(\d+)/.exec(page.url())?.[1])
    await page.getByRole('button', { name: 'Опубликовать' }).click()
    await expect(page.getByText('Тестирование опубликовано')).toBeVisible()
  })

  test('назначение по ссылке и по паролю', async ({ page }) => {
    const ends = new Date(Date.now() + 3 * 86_400_000).toISOString().slice(0, 10) + 'T18:00'
    await page.goto(`/admin/assignments/new?test=${state.testId}`)
    await tick(page, 'checkbox', state.byLink?.login ?? '')
    await page.getByLabel(/^Завершение прохождения/).fill(ends)
    await page.getByRole('combobox', { name: 'Учебная группа' }).fill(names.group)
    await page.getByRole('button', { name: 'Назначить (1)' }).click()
    // Первое назначение блокирует тестирование: подтверждение (FR-T-14).
    await page.getByRole('dialog', { name: 'Тестирование будет заблокировано' }).getByRole('button', { name: 'Да' }).click()
    await expect(page.getByText('Назначено: 1')).toBeVisible()
    state.link = (await page.locator('.fs-link-text').first().textContent()) ?? ''
    expect(state.link).toMatch(/\/link#.+/)

    await page.getByRole('button', { name: 'Назначить ещё' }).click()
    await tick(page, 'checkbox', state.byPassword?.login ?? '')
    await page.getByLabel(/^Завершение прохождения/).fill(ends)
    await tick(page, 'radio', 'По логину и паролю')
    await page.getByRole('combobox', { name: 'Учебная группа' }).fill(names.group)
    await page.getByRole('button', { name: 'Назначить (1)' }).click()
    await expect(page.getByText('Назначено: 1')).toBeVisible()

    // Основной фильтр списка назначений — тестирование (решение 133).
    await page.goto('/admin/assignments')
    await page.getByRole('combobox', { name: 'Тестирование' }).fill(tag)
    await page.getByRole('option', { name: new RegExp(`^${names.test}`) }).click()
    await expect(page).toHaveURL(new RegExp(`test=${state.testId}`))
    await expect(page.getByRole('row')).toHaveCount(3) // заголовок и два назначения
  })

  test('по ссылке: прохождение на русском с картинкой', async ({ browser }) => {
    const context = await browser.newContext({ storageState: undefined })
    const page = await context.newPage()
    await page.goto(state.link ?? '')
    await page.getByRole('radio', { name: 'Русский' }).check()
    await page.getByRole('button', { name: 'Начать' }).click()
    await answerAll(page, { correct: /^Верно/, saved: 'Ответ сохранён', next: 'Далее', image: 'схеме' })
    await page.getByRole('button', { name: 'Завершить тестирование' }).click()
    await page.getByRole('region', { name: 'Завершить тестирование?' }).getByRole('button', { name: 'Завершить', exact: true }).click()
    await expect(page.getByText('Тестирование пройдено')).toBeVisible()
    await expect(page.getByText('4 из 4')).toBeVisible()
    await expect(page.getByText('100 %', { exact: true })).toBeVisible()
    await context.close()
  })

  test('по паролю: смена пароля и прохождение на казахском', async ({ browser }) => {
    const person = state.byPassword
    if (!person) throw new Error('нет сотрудника')
    const context = await browser.newContext({ storageState: undefined })
    const page = await context.newPage()
    await page.goto('/')
    await page.getByRole('button', { name: 'ҚАЗ' }).click()
    await page.getByRole('textbox', { name: 'Логин', exact: true }).fill(person.login)
    await page.getByRole('textbox', { name: 'Құпиясөз', exact: true }).fill(person.password)
    await page.getByRole('button', { name: 'Кіру' }).click()

    const own = `Own-${tag}-pass`
    await page.getByRole('textbox', { name: 'Ағымдағы құпиясөз', exact: true }).fill(person.password)
    await page.getByRole('textbox', { name: 'Жаңа құпиясөз', exact: true }).fill(own)
    await page.getByRole('textbox', { name: 'Жаңа құпиясөзді қайталаңыз', exact: true }).fill(own)
    await page.getByRole('button', { name: 'Құпиясөзді ауыстыру' }).click()

    await expect(page.getByText(names.testKk)).toBeVisible()
    await page.getByRole('button', { name: 'Ашу' }).first().click()
    await page.getByRole('radio', { name: 'Қазақша' }).check()
    await page.getByRole('button', { name: 'Бастау' }).click()
    await answerAll(page, { correct: /^Дұрыс/, saved: 'Жауап сақталды', next: 'Әрі қарай', image: 'сызбада' })
    await page.getByRole('button', { name: 'Тестілеуді аяқтау' }).click()
    await page.getByRole('region', { name: 'Тестілеуді аяқтайсыз ба?' }).getByRole('button', { name: 'Аяқтау', exact: true }).click()
    await expect(page.getByText('Тестілеуден өттіңіз')).toBeVisible()
    await context.close()
  })

  test('отчёт по проекту и протокол в PDF', async ({ page }) => {
    await page.goto(`/admin/reports/projects/${state.projectId}`)
    await expect(page.getByRole('heading', { name: `Отчёт по проекту «${names.project}»` })).toBeVisible()
    await expect(page.getByText(state.byLink?.name ?? '-')).toBeVisible()
    await expect(page.getByText(state.byPassword?.name ?? '-')).toBeVisible()

    await page.goto(`/admin/tests/${state.testId}?tab=results`)
    const download = page.waitForEvent('download')
    await page.getByRole('link', { name: 'Скачать протокол PDF' }).click()
    const pdf = await download
    const body = await (await pdf.createReadStream()).toArray()
    expect(Buffer.concat(body).subarray(0, 5).toString()).toBe('%PDF-')
  })
})

/** Страница с сессией администратора (storageState проекта) — для подготовки данных. */
async function adminPage(browser: Browser, baseURL: string | undefined): Promise<Page> {
  const context = await browser.newContext({ storageState: adminState, baseURL })
  return context.newPage()
}

/**
 * Отвечает верно на все вопросы попытки по очереди: отмечает варианты, текст которых
 * начинается с correct, ждёт сохранения и переходит дальше. У вопроса с картинкой
 * (по тексту image) проверяет, что картинка выдана.
 */
async function answerAll(page: Page, o: { correct: RegExp; saved: string; next: string; image: string }) {
  let images = 0
  for (let n = 1; n <= 3; n++) {
    const question = page.locator('.ui-question')
    await expect(question.locator('.ui-option').first()).toBeVisible()
    if (await question.getByText(o.image).isVisible()) {
      await expect(question.locator('.ui-question__images img').first()).toBeVisible()
      images++
    }
    const options = question.locator('.ui-option').filter({ hasText: o.correct })
    for (const option of await options.all()) await option.click()
    await expect(page.getByText(o.saved)).toBeVisible()
    if (n < 3) await page.getByRole('button', { name: o.next }).click()
  }
  expect(images, 'вопрос с картинкой выдан').toBe(1)
}
