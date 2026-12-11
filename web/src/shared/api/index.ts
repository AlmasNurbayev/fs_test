// API-клиент на TS-типах из api/openapi.yaml (NFR-M-1, решение 51).
// Типы: npm run gen:api → schema.d.ts; файл не правится руками, актуальность проверяет CI.
import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

export type Schemas = components['schemas']
export type Me = Schemas['Me']
export type User = Schemas['User']
export type UserList = Schemas['UserList']
export type UserCreate = Schemas['UserCreate']
export type UserUpdate = Schemas['UserUpdate']
export type Client = Schemas['Client']
export type Examinee = Schemas['Examinee']
export type ExamineeCard = Schemas['ExamineeCard']
export type ExamineeDuplicates = Schemas['ExamineeDuplicates']
export type Project = Schemas['Project']
export type Software = Schemas['Software']
export type SoftwareVersion = Schemas['SoftwareVersion']
export type Topic = Schemas['Topic']
export type TopicCard = Schemas['TopicCard']
export type Question = Schemas['Question']
export type Test = Schemas['Test']
export type TestSummary = Schemas['TestSummary']
export type DisableImpact = Schemas['DisableImpact']
export type TestPool = Schemas['TestPool']
export type TestBody = Schemas['TestBody']
export type Assignment = Schemas['Assignment']
export type AssignmentStatus = Schemas['AssignmentStatus']
export type Candidate = Schemas['Candidate']
export type AssignmentCreated = Schemas['AssignmentCreated']
export type MyAssignment = Schemas['MyAssignment']
export type Attempt = Schemas['Attempt']
export type AttemptQuestionStatus = Schemas['AttemptQuestionStatus']
export type AttemptQuestionState = Schemas['AttemptQuestionState']
export type IssuedQuestion = Schemas['IssuedQuestion']
export type AttemptResult = Schemas['AttemptResult']
export type QuestionSummary = Schemas['QuestionSummary']
export type QuestionBody = Schemas['QuestionUpdate']
export type Session = Schemas['Session']
export type Role = Schemas['Role']
export type StaffRole = Schemas['StaffRole']
export type Lang = Schemas['Lang']

export const STAFF_ROLES: readonly StaffRole[] = ['admin', 'author', 'manager']

/** Права из матрицы в коде (internal/auth/roles.go); фронтенд только скрывает недоступное. */
export type Permission =
  | 'users.manage'
  | 'settings.manage'
  | 'api.spec'
  | 'sessions.any'
  | 'sessions.examinees'
  | 'clients.manage'
  | 'catalog.manage'
  | 'tests.manage'
  | 'assignments.manage'
  | 'questions.manage'
  | 'reports.personal'
  | 'reports.project'
  | 'reports.question_stats'
  | 'reports.attempt_details'
  | 'reports.correct_answers'
  | 'reports.attempt_events'
  | 'reports.export'
  | 'attempts.annul'
  | 'reports.protocol'
  | 'reports.certificate'

export function can(me: Me | null | undefined, perm: Permission): boolean {
  return !!me && me.permissions.includes(perm)
}

/** Читать список клиентов может и методист: ему нужен выбор владельца материала (FR-CL-2). */
export function canReadClients(me: Me | null | undefined): boolean {
  return can(me, 'clients.manage') || can(me, 'catalog.manage')
}

/** Проекты читают менеджер (ведёт их) и методист (собирает тестирования), FR-PT-1. */
export function canReadProjects(me: Me | null | undefined): boolean {
  return can(me, 'clients.manage') || can(me, 'tests.manage')
}

/** Темы читают администратор и менеджер (библиотеку и своих клиентов), решения 72, 85. */
export function canReadTopics(me: Me | null | undefined): boolean {
  return can(me, 'catalog.manage') || can(me, 'tests.manage') || can(me, 'clients.manage')
}

/** Справочник ПО читают все внутренние роли, ведёт — catalog.manage (FR-PT-7). */
export function canReadSoftware(me: Me | null | undefined): boolean {
  return can(me, 'catalog.manage') || can(me, 'tests.manage') || can(me, 'clients.manage')
}

export function isStaff(me: Me): boolean {
  return me.roles.some((r) => (STAFF_ROLES as readonly string[]).includes(r))
}

/** Заголовок защиты от CSRF (решение 57): его ставит клиент, в вызовах он не нужен. */
export const CSRF_HEADER = 'X-Requested-With'

// В спецификации заголовок обязателен у изменяющих операций, а ставит его клиент сам,
// поэтому из типов параметров он убирается.
type HeaderWithoutCsrf<P> = P extends { header?: infer H }
  ? [H] extends [undefined | never]
    ? P
    : Omit<P, 'header'> & { header?: Omit<NonNullable<H>, typeof CSRF_HEADER> }
  : P
type OperationWithoutCsrf<O> = O extends { parameters: infer P }
  ? Omit<O, 'parameters'> & { parameters: HeaderWithoutCsrf<P> }
  : O
export type ApiPaths = {
  [Path in keyof paths]: {
    [Method in keyof paths[Path]]: OperationWithoutCsrf<paths[Path][Method]>
  }
}

export const api = createClient<ApiPaths>({
  // Абсолютный адрес того же origin: Request вне браузера (тесты) не принимает относительный.
  baseUrl: `${globalThis.location?.origin ?? ''}/api/v1`,
  credentials: 'same-origin',
  headers: { [CSRF_HEADER]: 'fetch' },
  // fetch берётся в момент запроса, а не при создании клиента — так его можно подменить в тестах.
  fetch: (req) => globalThis.fetch(req),
})

/** Ошибка API в формате { code, message, details }. */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details: unknown
  /** Через сколько секунд повторить (Retry-After у 429). */
  readonly retryAfter: number | null

  constructor(status: number, body: Partial<Schemas['Error']> | undefined, retryAfter: number | null) {
    super(body?.message || `HTTP ${status}`)
    this.name = 'ApiError'
    this.status = status
    this.code = body?.code || (status >= 500 ? 'internal' : 'unknown')
    this.details = body?.details
    this.retryAfter = retryAfter
  }

  /** Ошибки полей: details.fields = { поле: код }. */
  get fields(): Record<string, string> {
    const d = this.details
    if (d && typeof d === 'object' && 'fields' in d && d.fields && typeof d.fields === 'object') {
      return d.fields as Record<string, string>
    }
    return {}
  }

  /** Дополнительный числовой параметр ошибки, например min_length. */
  detailNumber(key: string): number | undefined {
    const d = this.details
    if (d && typeof d === 'object' && key in d) {
      const v = (d as Record<string, unknown>)[key]
      return typeof v === 'number' ? v : undefined
    }
    return undefined
  }
}

type FetchResult<T> = { data?: T; error?: unknown; response: Response }

/** Возвращает данные или бросает ApiError — для TanStack Query. */
export async function unwrap<T>(request: Promise<FetchResult<T>>): Promise<T> {
  let res: FetchResult<T>
  try {
    res = await request
  } catch {
    throw new ApiError(0, { code: 'network', message: 'Нет связи с сервером' }, null)
  }
  if (!res.response.ok) {
    const ra = Number(res.response.headers.get('Retry-After'))
    throw new ApiError(
      res.response.status,
      res.error as Partial<Schemas['Error']> | undefined,
      Number.isFinite(ra) && ra > 0 ? ra : null,
    )
  }
  return res.data as T
}

export function isApiError(err: unknown, code?: string): err is ApiError {
  return err instanceof ApiError && (code === undefined || err.code === code)
}
