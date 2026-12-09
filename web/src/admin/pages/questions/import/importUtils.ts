// Вспомогательные функции экрана импорта вопросов (FR-IMP-1, FR-IMP-3).
import type { Schemas } from '@shared/api'

export type ImportRow = Schemas['ImportRow']
export type ImportPreview = Schemas['ImportPreview']
export type ImportProblem = Schemas['ImportProblem']

/** Ошибка (не предупреждение) в строке, которая будет сохранена: такую строку нужно исключить. */
export function rowHasErrors(r: ImportRow): boolean {
  return r.action !== 'skip' && r.problems.some((p) => !p.warning)
}

export interface Counts {
  create: number
  update: number
  /** Строки, которые не загрузятся: пропущенные сервером, с ошибками и не отмеченные. */
  skip: number
}

/** Итог «будет создано N, обновлено M, пропущено K» по отмеченным строкам. */
export function countRows(rows: ImportRow[], included: ReadonlySet<number>): Counts {
  const c: Counts = { create: 0, update: 0, skip: 0 }
  for (const r of rows) {
    if (!included.has(r.line) || r.action === 'skip' || rowHasErrors(r)) c.skip++
    else if (r.action === 'update') c.update++
    else c.create++
  }
  return c
}

/** Можно ли сохранять: есть что сохранять. */
export function canCommit(c: Counts): boolean {
  return c.create + c.update > 0
}

/** Строки, которые можно отметить: без ошибок и не пропущенные сервером (FR-IMP-3). */
export function cleanLines(rows: ImportRow[]): number[] {
  return rows.filter((r) => r.action !== 'skip' && !rowHasErrors(r)).map((r) => r.line)
}

/** Номера строк, которые не нужно загружать: сервер принимает список исключённых (FR-IMP-3). */
export function excludedLines(rows: ImportRow[], included: ReadonlySet<number>): number[] {
  return rows.filter((r) => !included.has(r.line)).map((r) => r.line)
}

/** Код проблемы файла из ответа 422 import_file_invalid. */
export function fileErrorCode(details: unknown): string | undefined {
  if (details && typeof details === 'object' && 'code' in details && typeof details.code === 'string') return details.code
  return undefined
}

/** Размер файла для журнала: «12 КБ», «3,4 МБ». */
export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} Б`
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} КБ`
  return `${(bytes / 1024 / 1024).toFixed(1).replace('.', ',')} МБ`
}

export interface ImportFields {
  mode: 'add' | 'add_update'
  ownerClientId: number | null
  topicId: number
  softwareId: number | null
  versionFromId: number | null
  versionToId: number | null
}

/**
 * Тело загрузки: текстовые поля, а файл последним — сервер пишет его потоком на диск и
 * должен успеть прочитать поля до него.
 */
export function uploadBody(f: ImportFields, file: File): FormData {
  const form = new FormData()
  form.append('mode', f.mode)
  if (f.ownerClientId !== null) form.append('owner_client_id', String(f.ownerClientId))
  form.append('topic_id', String(f.topicId))
  if (f.softwareId !== null) form.append('software_id', String(f.softwareId))
  if (f.versionFromId !== null) form.append('version_from_id', String(f.versionFromId))
  if (f.versionToId !== null) form.append('version_to_id', String(f.versionToId))
  form.append('file', file)
  return form
}
