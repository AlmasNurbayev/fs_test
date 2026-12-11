// Форма тестирования (FR-T-1, FR-T-4, FR-T-16): значения, тело запроса и подсчёт вопросов.
import { can, type Me, type Test, type TestBody } from '@shared/api'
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
  question_source: 'rules',
  question_ids: [],
  list_count: '',
}

/** Сколько вопросов вмещает набор (FR-T-9); то же проверяет сервер. */
export const MAX_LIST_QUESTIONS = 500

/** Добавляет вопросы в конец набора без повторов. */
export function addToList(ids: number[], added: number[]): number[] {
  return [...ids, ...added.filter((id) => !ids.includes(id))]
}

/** Сколько вопросов набора получит тестируемый: пустое поле — все. */
export function listTake(count: string, size: number): number {
  const n = Number(count)
  return count.trim() !== '' && Number.isInteger(n) && n > 0 ? n : size
}

/** Как poolState, но когда выдаётся весь набор, предупреждать о повторах незачем (FR-T-9). */
export function listState(have: number, take: number, size: number, ratio: number): 'ok' | 'repeats' | 'short' {
  const state = poolState(have, take, ratio)
  return state === 'repeats' && take === size ? 'ok' : state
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
    // У тестирования из набора правил нет: пустая строка пригодится, если вернуться к темам.
    rules: t.rules.length
      ? t.rules.map((r) => ({
          topic_id: String(r.topic_id),
          include_subtopics: r.include_subtopics,
          question_count: String(r.question_count),
        }))
      : [emptyRule],
    question_source: t.question_source,
    question_ids: t.pool.questions.map((q) => q.id),
    // «Все» остаётся пустым полем: добавленные потом вопросы тоже будут выдаваться все.
    list_count: t.list_count === null || t.list_count === t.pool.questions.length ? '' : String(t.list_count),
  }
}

export function testBody(v: TestForm): TestBody {
  const list = v.question_source === 'list'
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
    question_source: v.question_source,
    rules: list
      ? []
      : v.rules.map((r) => ({
          topic_id: Number(r.topic_id),
          include_subtopics: r.include_subtopics,
          question_count: Number(r.question_count),
        })),
    ...(list && {
      question_ids: v.question_ids,
      list_count: v.list_count.trim() === '' ? null : Number(v.list_count),
    }),
  }
}

/** Поля формы, в которые раскладываются ошибки сервера. */
export function testFields(rules: number) {
  const fields = [
    'name', 'name_kk', 'description', 'description_kk', 'lang_ru', 'software_version_id', 'pass_score',
    'max_attempts', 'result_visibility', 'rules', 'list_count',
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

/** Хватает ли вопросов на языке (FR-T-4): short — нельзя, repeats — предупреждение. */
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

/**
 * Вкладки карточки: основные данные с настройками и вопросы с языками — форма правки;
 * назначения и результаты — только в карточке сохранённого тестирования.
 */
export type TestTab = 'main' | 'questions' | 'assignments' | 'results'

const QUESTION_FIELDS = /^(question_source|question_ids|list_count|rules|software_|lang_)/

/** Куда перейти при ошибках полей: остаться, если ошибка есть на открытой вкладке. */
export function errorTab(fields: string[], current: TestTab): TestTab {
  const tabs = fields.map((f): TestTab => (QUESTION_FIELDS.test(f) ? 'questions' : 'main'))
  return tabs.includes(current) ? current : (tabs[0] ?? current)
}

/**
 * Можно ли назначить тестирование: опубликованное — с правом на назначения; черновик — ещё и
 * с правом на тестирования, он опубликуется вместе с первым назначением (решение 127). Проект —
 * действующий; в строке списка признака нет, его проверит карточка тестирования.
 */
export function canAssign(x: { status: 'draft' | 'published' | 'archived'; project_active?: boolean }, me: Me | null | undefined) {
  if (x.project_active === false || !can(me, 'assignments.manage')) return false
  return x.status === 'published' || (x.status === 'draft' && can(me, 'tests.manage'))
}
