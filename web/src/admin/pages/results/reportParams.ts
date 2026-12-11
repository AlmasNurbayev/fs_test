// Параметры отчётов в адресе: период по дате назначения (решение 116), группа, подразделение,
// отбор таблицы. Пустые значения в адрес не пишутся.
import { dayStart } from './resultUtils'

export type ReportParams = Record<string, string | undefined>

export function readParams(search: string, names: readonly string[]): ReportParams {
  const p = new URLSearchParams(search)
  return Object.fromEntries(names.map((n) => [n, p.get(n) ?? '']))
}

export function writeParams(path: string, params: ReportParams): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v) p.set(k, v)
  const query = p.toString()
  return query ? `${path}?${query}` : path
}

/** Период для API: `to` включает весь день. */
export function periodQuery(params: ReportParams) {
  return { from: dayStart(params.from ?? ''), to: dayStart(params.to ?? '', true) }
}

const positive = (v: string | undefined) => {
  const n = Number(v)
  return Number.isInteger(n) && n > 0 ? n : undefined
}

export const idParam = positive

/** Отбор и сортировка таблицы тестируемых — для выгрузки с теми же параметрами (FR-RE-1). */
export function rowsQuery(params: ReportParams) {
  return { test_id: idParam(params.test), status: params.status || undefined, q: params.q || undefined, sort: params.sort || undefined }
}
