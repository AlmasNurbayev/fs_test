import { describe, expect, it } from 'vitest'

import { testSchema } from '@shared/schemas'

import { addToList, emptyTest, errorTab, listState, listTake, poolState, previewRules, testActions, testBody } from './testForm'

const valid = { ...emptyTest, name_kk: ' Демалыс ', rules: [{ topic_id: '7', include_subtopics: true, question_count: '5' }] }

describe('форма тестирования', () => {
  // FR-T-4, решение 84: меньше нужного — нельзя, меньше 1,5-кратного — предупреждение.
  it('оценивает запас вопросов', () => {
    expect(poolState(9, 10, 1.5)).toBe('short')
    expect(poolState(10, 10, 1.5)).toBe('repeats')
    expect(poolState(14, 10, 1.5)).toBe('repeats')
    expect(poolState(15, 10, 1.5)).toBe('ok')
  })

  it('отправляет на подсчёт только выбранные темы без повторов', () => {
    const rule = (topic_id: string, question_count: string) => ({ topic_id, include_subtopics: true, question_count })
    const { rows, body } = previewRules([rule('', '3'), rule('7', ''), rule('7', '2'), rule('8', '2')])
    expect(rows).toEqual([1, 3])
    expect(body.map((r) => [r.topic_id, r.question_count])).toEqual([[7, 0], [8, 2]])
  })

  it('переводит минуты в секунды и принимает название на одном языке', () => {
    const body = testBody(testSchema.parse({ ...valid, time_limit_min: '30', pass_score: '70,5' }))
    expect(body).toMatchObject({ name: null, name_kk: 'Демалыс', time_limit_sec: 1800, pass_score: 70.5 })
  })

  it('требует название, язык, правило и версию выбранного ПО', () => {
    const paths = (change: object) =>
      testSchema.safeParse({ ...valid, ...change }).error?.issues.map((i) => i.path.join('.')) ?? []
    expect(paths({})).toEqual([])
    expect(paths({ name_kk: '' })).toContain('name')
    expect(paths({ lang_ru: false })).toContain('lang_ru')
    expect(paths({ rules: [] })).toContain('rules')
    expect(paths({ software_id: '1' })).toContain('software_version_id')
    expect(paths({ pass_score: '101' })).toContain('pass_score')
    expect(paths({ pass_mode: 'points', pass_score: '101' })).toEqual([])
  })
})

describe('testActions (FR-T-12, FR-T-14, решение 90)', () => {
  const at = (status: 'draft' | 'published' | 'archived', assigned = false, projectActive = true) =>
    testActions({ status, first_assigned_at: assigned ? '2026-12-08T00:00:00Z' : null, project_active: projectActive })

  it('черновик: опубликовать, в архив, удалить', () => {
    expect(at('draft')).toEqual({ publish: true, unpublish: false, archive: true, restore: false, remove: true })
  })

  it('назначенное: только архив и возврат из него', () => {
    expect(at('published', true)).toEqual({ publish: false, unpublish: false, archive: true, restore: false, remove: false })
    expect(at('archived', true)).toEqual({ publish: false, unpublish: false, archive: false, restore: true, remove: false })
  })

  it('в архивном проекте не публикуют и не возвращают', () => {
    expect(at('draft', false, false).publish).toBe(false)
    expect(at('archived', false, false).restore).toBe(false)
  })
})

describe('набор конкретных вопросов (FR-T-9)', () => {
  const list = { ...valid, question_source: 'list' as const, question_ids: [3, 1], rules: [emptyTest.rules[0]!] }

  it('не проверяет оставшиеся правила и требует вопросы', () => {
    expect(testSchema.safeParse(list).success).toBe(true)
    expect(testSchema.safeParse({ ...list, question_ids: [] }).success).toBe(false)
    expect(testSchema.safeParse({ ...list, list_count: '3' }).success).toBe(false)
    expect(testSchema.safeParse({ ...list, list_count: '1' }).success).toBe(true)
  })

  it('отправляет набор без правил; пустое число — все', () => {
    expect(testBody(list)).toMatchObject({ question_source: 'list', question_ids: [3, 1], list_count: null, rules: [] })
    expect(testBody({ ...list, list_count: '1' }).list_count).toBe(1)
    expect(testBody(valid)).not.toHaveProperty('question_ids')
  })

  it('считает, сколько получит тестируемый и когда предупреждать', () => {
    expect(listTake('', 5)).toBe(5)
    expect(listTake('2', 5)).toBe(2)
    expect(listState(5, 5, 5, 1.5)).toBe('ok')
    expect(listState(4, 5, 5, 1.5)).toBe('short')
    expect(listState(5, 4, 5, 1.5)).toBe('repeats')
    expect(addToList([1, 2], [2, 3])).toEqual([1, 2, 3])
  })
})

describe('вкладки редактора', () => {
  it('открывают ту, где ошибка, если на текущей ошибок нет', () => {
    expect(errorTab(['rules'], 'main')).toBe('questions')
    expect(errorTab(['name'], 'questions')).toBe('main')
    expect(errorTab(['name', 'lang_ru'], 'questions')).toBe('questions')
    expect(errorTab([], 'main')).toBe('main')
  })
})
