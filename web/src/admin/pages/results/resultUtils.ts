// Результаты: фильтры списка попыток в адресе, период, длительность и итог (FR-R-1, FR-AN-4).
import type { Schemas } from '@shared/api'

export type AttemptRow = Schemas['AttemptRow']
export type AttemptReview = Schemas['AttemptReview']
export type ReviewQuestion = Schemas['ReviewQuestion']
export type AttemptEvent = Schemas['AttemptEvent']

export type ResultChoice = 'passed' | 'failed'
export type AnnulledChoice = 'without' | 'only'

export interface ResultsFilter {
  client: number | 'all'
  project: number | undefined
  test: number | undefined
  assignment: number | undefined
  examinee: number | undefined
  group: string
  q: string
  from: string // ГГГГ-ММ-ДД, включительно
  to: string // ГГГГ-ММ-ДД, включительно
  status: 'in_progress' | 'finished' | undefined
  result: ResultChoice | undefined
  annulled: AnnulledChoice | undefined // не задан — все, аннулированные с пометкой
}

const positive = (v: string | null) => {
  const n = Number(v)
  return Number.isInteger(n) && n > 0 ? n : undefined
}
const isDate = (v: string | null): v is string => !!v && /^\d{4}-\d{2}-\d{2}$/.test(v)
const oneOf = <V extends string>(v: string | null, list: readonly V[]) => (list.includes(v as V) ? (v as V) : undefined)

export function parseResultsFilter(search: string): ResultsFilter {
  const p = new URLSearchParams(search)
  const from = p.get('from')
  const to = p.get('to')
  return {
    client: positive(p.get('client')) ?? 'all',
    project: positive(p.get('project')),
    test: positive(p.get('test')),
    assignment: positive(p.get('assignment')),
    examinee: positive(p.get('examinee')),
    group: p.get('group') ?? '',
    q: p.get('q') ?? '',
    from: isDate(from) ? from : '',
    to: isDate(to) ? to : '',
    status: oneOf(p.get('status'), ['in_progress', 'finished'] as const),
    result: oneOf(p.get('result'), ['passed', 'failed'] as const),
    annulled: oneOf(p.get('annulled'), ['without', 'only'] as const),
  }
}

export function resultsHref(f: Partial<ResultsFilter>): string {
  const p = new URLSearchParams()
  if (f.client && f.client !== 'all') p.set('client', String(f.client))
  for (const name of ['project', 'test', 'assignment', 'examinee'] as const) {
    const v = f[name]
    if (v) p.set(name, String(v))
  }
  for (const name of ['group', 'q', 'from', 'to', 'status', 'result', 'annulled'] as const) {
    const v = f[name]
    if (v) p.set(name, v)
  }
  const query = p.toString()
  return query ? `/results?${query}` : '/results'
}

/** Начало дня в поясе браузера — в UTC для API; `nextDay` — начало следующего дня (граница «по»). */
export function dayStart(date: string, nextDay = false): string | undefined {
  if (!isDate(date)) return undefined
  const [y, m, d] = date.split('-').map(Number)
  return new Date(y ?? 0, (m ?? 1) - 1, (d ?? 1) + (nextDay ? 1 : 0)).toISOString()
}

/** Параметры запроса `GET /attempts` по фильтру. */
export function attemptsQuery(f: ResultsFilter) {
  return {
    client_id: f.client === 'all' ? undefined : f.client,
    project_id: f.project,
    test_id: f.test,
    assignment_id: f.assignment,
    examinee_id: f.examinee,
    training_group: f.group || undefined,
    q: f.q || undefined,
    from: dayStart(f.from),
    to: dayStart(f.to, true),
    status: f.status,
    passed: f.result === undefined ? undefined : f.result === 'passed',
    annulled: f.annulled === undefined ? undefined : f.annulled === 'only',
  }
}

/** Затраченное время «1 ч 05 мин», «12 мин 30 с». */
export function formatDuration(sec: number | null | undefined): string {
  if (sec === null || sec === undefined) return '—'
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  if (h > 0) return `${h} ч ${String(m).padStart(2, '0')} мин`
  if (m > 0) return `${m} мин ${String(s).padStart(2, '0')} с`
  return `${s} с`
}

/** Число без лишних нулей: 2, 2.5, 0.25. */
export function formatScore(v: number | null | undefined): string {
  if (v === null || v === undefined) return '—'
  return String(Math.round(v * 100) / 100)
}

/** Итог попытки для метки: идёт, сдал, не сдал. Аннулирование показывается отдельно. */
export function verdict(a: Pick<AttemptRow, 'status' | 'passed'>): 'in_progress' | 'passed' | 'failed' {
  if (a.status === 'in_progress') return 'in_progress'
  return a.passed ? 'passed' : 'failed'
}

/** Есть ли в попытке тексты на другом языке, чем язык попытки (FR-LANG-7). */
export function hasOtherLang(questions: ReviewQuestion[], lang: 'ru' | 'kk'): boolean {
  return questions.some((q) => (lang === 'ru' ? q.text_kk : q.text) !== null)
}

/** Текст на выбранном языке, а без него — на другом с пометкой. */
export function inLang(ru: string | null, kk: string | null, lang: 'ru' | 'kk'): { text: string; fallback: boolean } {
  const want = lang === 'ru' ? ru : kk
  if (want !== null) return { text: want, fallback: false }
  return { text: (lang === 'ru' ? kk : ru) ?? '', fallback: true }
}

export type ExportQuery = Record<string, string | number | undefined>

/** Параметры адреса без пустых значений. */
function searchParams(query: ExportQuery): URLSearchParams {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) if (v !== undefined && v !== '') p.set(k, String(v))
  return p
}

/** Адрес выгрузки отчёта `path` (путь в API без /export) с параметрами экрана; пустые не пишутся. */
export function exportHref(path: string, query: ExportQuery, format: 'pdf' | 'xlsx'): string {
  const p = searchParams(query)
  p.set('format', format)
  return `/api/v1${path}/export?${p.toString()}`
}

/** Протокол проверки знаний по тестированию (FR-RE-5, решение 129): PDF с отбором вкладки. */
export function protocolHref(testId: number, query: ExportQuery): string {
  const qs = searchParams(query).toString()
  return `/api/v1/reports/tests/${testId}/protocol${qs ? `?${qs}` : ''}`
}

/** Адрес PDF сертификата для сотрудников (FR-RE-6). */
export const certificateHref = (id: number) => `/api/v1/certificates/${id}/pdf`
