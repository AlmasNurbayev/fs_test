// Схемы форм Zod (решение 49) — общий модуль, отдельно от компонентов. Тексты ошибок — ключи
// словаря field.*: схемы не зависят ни от языка, ни от UI-кита. Окончательную проверку
// делает сервер (минимальная длина пароля — настройка password_min_length).
import * as z from 'zod/mini'

// zod/mini — ради размера сборки интерфейса тестируемого (около 6 КБ gzip против 25 КБ).

const required = 'field.required'
const tooLong = 'field.too_long'

export const loginSchema = z.object({
  login: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(254, tooLong)),
  password: z.string().check(z.minLength(1, required), z.maxLength(256, tooLong)),
})
export type LoginForm = z.infer<typeof loginSchema>

export const changePasswordSchema = z
  .object({
    current_password: z.string().check(z.minLength(1, required)),
    new_password: z.string().check(z.minLength(1, required), z.maxLength(256, tooLong)),
    confirm: z.string().check(z.minLength(1, required)),
  })
  .check(
    z.refine((v) => v.new_password === v.confirm, { path: ['confirm'], message: 'field.mismatch' }),
    z.refine((v) => v.new_password !== v.current_password, { path: ['new_password'], message: 'field.same_password' }),
  )
export type ChangePasswordForm = z.infer<typeof changePasswordSchema>

const staffRole = z.enum(['admin', 'author', 'manager'])
const emailFormat = z.email()

const userFields = {
  full_name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(200, tooLong)),
  email: z
    .string()
    .check(
      z.trim(),
      z.maxLength(254, tooLong),
      z.refine((v) => v === '' || z.safeParse(emailFormat, v).success, 'field.email'),
    ),
  roles: z.array(staffRole).check(z.minLength(1, required)),
}

export const userCreateSchema = z.object({
  login: z.string().check(z.trim(), z.regex(/^[A-Za-z0-9._@-]{3,64}$/, 'field.login_format')),
  ...userFields,
  /** Пустой — пароль сгенерирует сервер и покажет один раз. */
  password: z.string().check(z.maxLength(256, tooLong)),
})
export type UserCreateForm = z.infer<typeof userCreateSchema>

export const userUpdateSchema = z.object({
  ...userFields,
  is_active: z.boolean(),
})
export type UserUpdateForm = z.infer<typeof userUpdateSchema>

/** Необязательная строка формы не длиннее max символов. */
const optionalText = (max: number) => z.string().check(z.trim(), z.maxLength(max, tooLong))

/** Реквизиты организатора (FR-RE-7): ограничения — как в api/openapi.yaml (updateOrganizer). */
export const organizerSchema = z.object({
  name: optionalText(300),
  requisites: optionalText(2000),
})
export type OrganizerForm = z.infer<typeof organizerSchema>

/** Клиент (FR-CL-1): ограничения — как в api/openapi.yaml (ClientFields). */
export const clientSchema = z.object({
  code: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(50, tooLong)),
  name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(200, tooLong)),
  inn: optionalText(100),
  contact_name: optionalText(200),
  email: userFields.email,
  phone: optionalText(50),
  note: optionalText(2000),
  /** false — в архиве; в форме создания не показывается. */
  is_active: z.boolean(),
})
export type ClientForm = z.infer<typeof clientSchema>

/** Проект клиента (FR-PT-1): ограничения — как в api/openapi.yaml (ProjectCreate). */
export const projectSchema = z.object({
  name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(200, tooLong)),
  description: optionalText(2000),
  /** false — в архиве; в форме создания не показывается. */
  is_active: z.boolean(),
})
export type ProjectForm = z.infer<typeof projectSchema>

/** ПО из справочника (FR-PT-7). */
export const softwareSchema = z.object({
  name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(200, tooLong)),
  short_name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(50, tooLong)),
  is_active: z.boolean(),
})
export type SoftwareForm = z.infer<typeof softwareSchema>

/** Тема банка (FR-PT-1a); родитель выбирается отдельно от формы. */
export const topicSchema = z.object({
  name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(200, tooLong)),
  /** Казахское название необязательно (решение 80). */
  name_kk: optionalText(200),
  description: optionalText(2000),
  is_active: z.boolean(),
})
export type TopicForm = z.infer<typeof topicSchema>

const answerOption = z.object({
  text: optionalText(1000),
  text_kk: optionalText(1000),
  is_correct: z.boolean(),
})

type Languages = { text: string; text_kk: string; options: { text: string; text_kk: string }[] }

/** Начат ли язык: тогда на нём нужны текст вопроса и все варианты (FR-LANG-2). */
const started = (v: Languages, key: 'text' | 'text_kk') => v[key] !== '' || v.options.some((o) => o[key] !== '')
const anyLanguage = (v: Languages) => started(v, 'text') || started(v, 'text_kk')

/**
 * Вопрос банка (FR-Q-1…4, FR-Q-11). Списки выбора в форме — строки, пустая — «не задано»;
 * вес — строка с запятой или точкой.
 */
export const questionSchema = z
  .object({
    topic_id: z.string().check(z.minLength(1, required)),
    type: z.enum(['single', 'multi']),
    /** Русский и казахский равноправны, нужен хотя бы один (FR-LANG-1). */
    text: optionalText(4000),
    weight: z
      .string()
      .check(
        z.trim(),
        z.refine((v) => /^\d{1,4}([.,]\d{1,2})?$/.test(v) && Number(v.replace(',', '.')) > 0, 'field.weight'),
      ),
    difficulty: z.enum(['', '1', '2', '3']),
    explanation: optionalText(4000),
    text_kk: optionalText(4000),
    explanation_kk: optionalText(4000),
    software_id: z.string(),
    version_from_id: z.string(),
    version_to_id: z.string(),
    is_active: z.boolean(),
    options: z.array(answerOption).check(z.minLength(2, 'field.options_count'), z.maxLength(10, 'field.options_count')),
    /** Загруженные картинки по порядку (FR-IMG-1). */
    image_ids: z.array(z.number()),
  })
  .check(
    // Сначала заполненность языков: пустые тексты важнее отметок правильных ответов.
    z.refine(anyLanguage, { path: ['text'], message: 'field.any_language' }),
    z.refine(anyLanguage, { path: ['options'], message: 'field.option_text' }),
    z.refine((v) => !started(v, 'text') || v.text !== '', { path: ['text'], message: 'field.language_text' }),
    z.refine((v) => !started(v, 'text_kk') || v.text_kk !== '', { path: ['text_kk'], message: 'field.language_text' }),
    z.refine((v) => !started(v, 'text') || v.options.every((o) => o.text !== ''), { path: ['options'], message: 'field.options_ru' }),
    z.refine((v) => !started(v, 'text_kk') || v.options.every((o) => o.text_kk !== ''), { path: ['options'], message: 'field.options_kk' }),
    z.refine((v) => v.options.some((o) => o.is_correct), { path: ['options'], message: 'field.no_correct' }),
    z.refine((v) => v.type !== 'single' || v.options.filter((o) => o.is_correct).length <= 1, {
      path: ['options'],
      message: 'field.single_correct',
    }),
    z.refine((v) => v.software_id === '' || v.version_from_id !== '', { path: ['version_from_id'], message: required }),
  )
export type QuestionForm = z.infer<typeof questionSchema>

/** Номер версии — целое от 0 до 9999 (решение 71); в форме — строка. */
const versionNumber = z.string().check(z.trim(), z.regex(/^\d{1,4}$/, 'field.version_number'))

/** Версия ПО: мажор, минор и релиз; пустой релиз — 0 (решение 71). */
export const versionSchema = z.object({
  major: versionNumber,
  minor: versionNumber,
  release: z.string().check(z.trim(), z.regex(/^\d{0,4}$/, 'field.version_number')),
})
export type VersionForm = z.infer<typeof versionSchema>

/** Автогенерация сотрудников (FR-CL-7): ФИО — по строке на человека, не больше 200. */
export const examineeGenerateSchema = z.object({
  people: z.string().check(
    z.refine((v) => v.trim() !== '', required),
    z.refine((v) => parsePeople(v).length <= 200, 'field.too_many'),
    z.refine((v) => parsePeople(v).every((p) => p.full_name !== '' && p.full_name.length <= 200), 'field.people_line'),
    z.refine((v) => parsePeople(v).every((p) => (p.personnel_no ?? '').length <= 50), 'field.personnel_no_long'),
  ),
  position: optionalText(200),
  department: optionalText(200),
})
export type ExamineeGenerateForm = z.infer<typeof examineeGenerateSchema>

/** Строка списка автогенерации: ФИО и необязательный табельный номер (FR-CL-7, решение 70). */
export type PersonLine = { full_name: string; personnel_no: string | null }

/**
 * Разбирает список сотрудников: строка — «ФИО» или «ФИО<Tab>табельный номер»
 * (две колонки, скопированные из Excel); вместо табуляции можно «;». Пустые строки пропускаются.
 */
export function parsePeople(v: string): PersonLine[] {
  // Строки делятся до обрезки пробелов: иначе потерялась бы табуляция перед номером без ФИО.
  return v
    .split('\n')
    .filter((line) => line.trim() !== '')
    .map((line) => {
      const m = /[\t;]/.exec(line)
      if (!m) return { full_name: line.trim(), personnel_no: null }
      return { full_name: line.slice(0, m.index).trim(), personnel_no: textOrNull(line.slice(m.index + 1)) }
    })
}

/** Непустые строки текста без пробелов по краям. */
export function splitLines(v: string): string[] {
  return v
    .split('\n')
    .map((s) => s.trim())
    .filter((s) => s !== '')
}

/** Сотрудник клиента (FR-CL-4). */
export const examineeSchema = z.object({
  full_name: z.string().check(z.trim(), z.minLength(1, required), z.maxLength(200, tooLong)),
  email: userFields.email,
  personnel_no: optionalText(50),
  is_active: z.boolean(),
})
export type ExamineeForm = z.infer<typeof examineeSchema>

/** Новая запись истории должностей (FR-CL-8): нужна должность или подразделение. */
export const jobSchema = z
  .object({
    position: optionalText(200),
    department: optionalText(200),
    valid_from: z.string(),
  })
  .check(z.refine((v) => v.position.trim() !== '' || v.department.trim() !== '', { path: ['position'], message: 'field.position_or_department' }))
export type JobForm = z.infer<typeof jobSchema>

/** Пустая строка формы → null в API. */
export function textOrNull(v: string): string | null {
  const s = v.trim()
  return s === '' ? null : s
}

/** Пустой e-mail формы → null в API. */
export function emailOrNull(v: string): string | null {
  const s = v.trim()
  return s === '' ? null : s
}

/** Целое число из строки формы в пределах [min, max]. */
const intIn = (min: number, max: number) => (v: string) => /^\d+$/.test(v.trim()) && Number(v) >= min && Number(v) <= max
const score = (v: string) => /^\d+([.,]\d{1,2})?$/.test(v.trim())

/** Тестирование (FR-T-1, FR-T-16, решение 83). Числа и списки выбора в форме — строки. */
export const testSchema = z
  .object({
    name: optionalText(200),
    name_kk: optionalText(200),
    description: optionalText(4000),
    description_kk: optionalText(4000),
    lang_ru: z.boolean(),
    lang_kk: z.boolean(),
    software_id: z.string(),
    software_version_id: z.string(),
    time_limit_min: z.string().check(z.refine((v) => v.trim() === '' || intIn(1, 1440)(v), 'field.time_limit')),
    pass_mode: z.enum(['percent', 'points']),
    pass_score: z.string().check(z.refine(score, 'field.pass_score')),
    max_attempts: z.string().check(z.refine(intIn(1, 100), 'field.attempts')),
    shuffle_questions: z.boolean(),
    shuffle_options: z.boolean(),
    result_visibility: z.enum(['none', 'summary', 'review', 'review_with_answers']),
    issue_certificate: z.boolean(),
    // Состав: по темам (rules) или набор конкретных вопросов (question_ids, FR-T-9). Проверяется
    // только выбранный, поэтому проверки — ниже, а не у полей.
    question_source: z.enum(['rules', 'list']),
    rules: z.array(z.object({ topic_id: z.string(), include_subtopics: z.boolean(), question_count: z.string() })),
    question_ids: z.array(z.number()),
    list_count: z.string(),
  })
  .check(
    z.superRefine((v, ctx) => {
      const fail = (path: (string | number)[], message: string) => ctx.addIssue({ code: 'custom', path, message })
      if (v.question_source === 'list') {
        if (v.question_ids.length === 0) fail(['question_ids'], 'field.list_empty')
        else if (v.question_ids.length > 500) fail(['question_ids'], 'field.list_too_long')
        const count = v.list_count.trim()
        if (count !== '' && !intIn(1, v.question_ids.length)(count)) fail(['list_count'], 'field.list_count')
        return
      }
      if (v.rules.length === 0) fail(['rules'], required)
      v.rules.forEach((r, i) => {
        if (r.topic_id === '') fail(['rules', i, 'topic_id'], required)
        if (!intIn(1, 1000)(r.question_count)) fail(['rules', i, 'question_count'], 'field.question_count')
      })
    }),
    z.refine((v) => v.name !== '' || v.name_kk !== '', { path: ['name'], message: 'field.name_any_language' }),
    z.refine((v) => v.lang_ru || v.lang_kk, { path: ['lang_ru'], message: 'field.language_required' }),
    z.refine((v) => v.software_id === '' || v.software_version_id !== '', { path: ['software_version_id'], message: required }),
    z.refine((v) => v.pass_mode !== 'percent' || Number(v.pass_score.replace(',', '.')) <= 100, {
      path: ['pass_score'],
      message: 'field.pass_score',
    }),
  )
export type TestForm = z.infer<typeof testSchema>

/** Назначение тестирования (FR-AS-2). Дата и время — местные в выбранном поясе. */
export const assignmentSchema = z
  .object({
    ends_at: z.string().check(z.minLength(1, required)),
    time_zone: z.string().check(z.minLength(1, required)),
    starts_at: z.string(),
    access_method: z.enum(['password', 'link']),
    max_attempts: z.string(),
    training_group: z.string().check(z.maxLength(200, tooLong)),
    comment: z.string().check(z.maxLength(2000, tooLong)),
  })
  .check(
    // По ссылке попытка всегда одна (решение 93), поле не проверяется.
    z.refine((v) => v.access_method === 'link' || intIn(1, 100)(v.max_attempts), {
      path: ['max_attempts'],
      message: 'field.attempts',
    }),
    z.refine((v) => v.starts_at === '' || v.ends_at === '' || v.starts_at < v.ends_at, {
      path: ['starts_at'],
      message: 'field.after_end',
    }),
  )
export type AssignmentForm = z.infer<typeof assignmentSchema>
