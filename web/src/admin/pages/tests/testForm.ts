// Форма тестирования (FR-T-1, FR-T-4, FR-T-16): значения, тело запроса и подсчёт вопросов.
import type { Test, TestBody } from '@shared/api'
import { textOrNull, type TestForm } from '@shared/schemas'

export const emptyRule: TestForm['rules'][number] = { topic_id: '', include_subtopics: true, question_count: '' }

export const emptyTest: TestForm = {
  name: '',
  name_kk: '',
  description: '',
  description_kk: '',
  lang_ru: true,
  lang_kk: false,
  software_id: '',
  software_version_id: '',
  time_limit_min: '',
  pass_mode: 'percent',
  pass_score: '70',
  max_attempts: '1',
  shuffle_questions: true,
  shuffle_options: true,
  result_visibility: 'summary',
  issue_certificate: false,
  rules: [emptyRule],
}

export function testToForm(t: Test): TestForm {
  return {
    name: t.name ?? '',
    name_kk: t.name_kk ?? '',
    description: t.description ?? '',
    description_kk: t.description_kk ?? '',
    lang_ru: t.lang_ru,
    lang_kk: t.lang_kk,
    software_id: t.software_id === null ? '' : String(t.software_id),
    software_version_id: t.software_version_id === null ? '' : String(t.software_version_id),
    time_limit_min: t.time_limit_sec === null ? '' : String(Math.round(t.time_limit_sec / 60)),
    pass_mode: t.pass_mode,
    pass_score: String(t.pass_score),
    max_attempts: String(t.max_attempts),
    shuffle_questions: t.shuffle_questions,
    shuffle_options: t.shuffle_options,
    result_visibility: t.result_visibility,
    issue_certificate: t.issue_certificate,
    rules: t.rules.map((r) => ({
      topic_id: String(r.topic_id),
      include_subtopics: r.include_subtopics,
      question_count: String(r.question_count),
    })),
  }
}

export function testBody(v: TestForm): TestBody {
  return {
    name: textOrNull(v.name),
    name_kk: textOrNull(v.name_kk),
    description: textOrNull(v.description),
    description_kk: textOrNull(v.description_kk),
    lang_ru: v.lang_ru,
    lang_kk: v.lang_kk,
    software_version_id: v.software_version_id === '' ? null : Number(v.software_version_id),
    time_limit_sec: v.time_limit_min.trim() === '' ? null : Number(v.time_limit_min) * 60,
    pass_mode: v.pass_mode,
    pass_score: Number(v.pass_score.trim().replace(',', '.')),
    max_attempts: Number(v.max_attempts),
    shuffle_questions: v.shuffle_questions,
    shuffle_options: v.shuffle_options,
    result_visibility: v.result_visibility,
    issue_certificate: v.issue_certificate,
    rules: v.rules.map((r) => ({
      topic_id: Number(r.topic_id),
      include_subtopics: r.include_subtopics,
      question_count: Number(r.question_count),
    })),
  }
}

/** Поля формы, в которые раскладываются ошибки сервера. */
export function testFields(rules: number) {
  const fields = [
    'name', 'name_kk', 'description', 'description_kk', 'lang_ru', 'software_version_id', 'pass_score',
    'max_attempts', 'result_visibility', 'rules',
  ] as const
  const perRule = Array.from({ length: rules }, (_, i) => [`rules.${i}.topic_id`, `rules.${i}.question_count`] as const)
  return [...fields, ...perRule.flat()]
}

/**
 * Что отправить на предварительный подсчёт: правила с выбранной темой, без повторов.
 * rows[i] — номер строки формы для i-го отправленного правила.
 */
export function previewRules(rules: TestForm['rules']) {
  const seen = new Set<string>()
  const rows: number[] = []
  const body: TestBody['rules'] = []
  rules.forEach((r, row) => {
    if (r.topic_id === '' || seen.has(r.topic_id)) return
    seen.add(r.topic_id)
    const count = Number(r.question_count)
    rows.push(row)
    body.push({
      topic_id: Number(r.topic_id),
      include_subtopics: r.include_subtopics,
      question_count: Number.isInteger(count) && count > 0 && count <= 1000 ? count : 0,
    })
  })
  return { rows, body }
}

/** Хватает ли вопросов правилу на языке (FR-T-4): short — нельзя, repeats — предупреждение. */
export function poolState(have: number, needed: number, ratio: number): 'ok' | 'repeats' | 'short' {
  if (have < needed) return 'short'
  return have < needed * ratio ? 'repeats' : 'ok'
}

export type TestAction = 'publish' | 'unpublish' | 'archive' | 'restore'

/**
 * Что можно сделать с тестированием (FR-T-12, FR-T-14, решение 90). Это только про кнопки:
 * проверяет всё сервер.
 */
export function testActions(x: { status: 'draft' | 'published' | 'archived'; first_assigned_at: string | null; project_active: boolean }) {
  const assigned = x.first_assigned_at !== null
  return {
    publish: x.status === 'draft' && x.project_active,
    unpublish: x.status === 'published' && !assigned,
    archive: x.status !== 'archived',
    restore: x.status === 'archived' && x.project_active,
    remove: !assigned,
  }
}
