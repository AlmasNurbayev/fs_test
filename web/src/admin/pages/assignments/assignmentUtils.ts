// Назначения: фильтры в адресе, срок в выбранном поясе, ссылки для рассылки (FR-AS-*).
import { isApiError, type Assignment, type AssignmentStatus, type Candidate } from '@shared/api'
import { formatDateTime } from '@shared/format'

export const ASSIGNMENT_STATUSES: readonly AssignmentStatus[] = [
  'not_started',
  'in_progress',
  'passed',
  'failed',
  'annulled',
  'expired',
  'revoked',
]

export function statusTone(status: AssignmentStatus): 'success' | 'error' | 'warning' | 'accent' | undefined {
  if (status === 'passed') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'expired' || status === 'annulled') return 'warning'
  return status === 'in_progress' ? 'accent' : undefined
}

/** Срок показывается в поясе, выбранном при назначении (FR-AS-2). */
export function formatInZone(iso: string, timeZone: string): string {
  try {
    return new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeStyle: 'short', timeZone }).format(new Date(iso))
  } catch {
    // Браузер не знает пояс — показываем в своём.
    return formatDateTime(iso)
  }
}

/** Пояса для выбора; пояс из настроек есть в списке, даже если браузер называет его иначе. */
export function timeZones(current: string): string[] {
  const all = Intl.supportedValuesOf('timeZone')
  return current && !all.includes(current) ? [current, ...all] : all
}

export interface AssignmentsFilter {
  test: number | undefined
  client: number | 'all'
  status: AssignmentStatus | undefined
  group: string
  q: string
}

const positive = (v: string | null) => {
  const n = Number(v)
  return Number.isInteger(n) && n > 0 ? n : undefined
}

export function parseAssignmentsFilter(search: string): AssignmentsFilter {
  const p = new URLSearchParams(search)
  const status = p.get('status') as AssignmentStatus | null
  return {
    test: positive(p.get('test')),
    client: positive(p.get('client')) ?? 'all',
    status: status && ASSIGNMENT_STATUSES.includes(status) ? status : undefined,
    group: p.get('group') ?? '',
    q: p.get('q') ?? '',
  }
}

export function assignmentsHref(f: Partial<AssignmentsFilter>): string {
  const p = new URLSearchParams()
  if (f.test) p.set('test', String(f.test))
  if (f.client && f.client !== 'all') p.set('client', String(f.client))
  if (f.status) p.set('status', f.status)
  if (f.group) p.set('group', f.group)
  if (f.q) p.set('q', f.q)
  const query = p.toString()
  return query ? `/assignments?${query}` : '/assignments'
}

/** Причины отказа действия над назначениями (`409 assignments_rejected`). */
export function rejectedItems(err: unknown): { id: number; code: string }[] {
  if (!isApiError(err, 'assignments_rejected')) return []
  const details = err.details as { items?: { id: number; code: string }[] } | undefined
  return details?.items ?? []
}

export const withLinks = (list: Assignment[]) => list.filter((a) => !!a.link?.url)

/** «ФИО<табуляция>ссылка» по строке на человека — вставить в письмо или таблицу. */
export function linksText(list: Assignment[]): string {
  return withLinks(list)
    .map((a) => `${a.full_name}\t${a.link?.url}`)
    .join('\n')
}

// Значение, начинающееся со знака формулы, Excel выполнил бы — перед ним ставится апостроф.
const cell = (v: string) => {
  const safe = /^[=+\-@\t\r]/.test(v) ? `'${v}` : v
  return `"${safe.replaceAll('"', '""')}"`
}

/** CSV для Excel: метка UTF-8 и разделитель «;». */
export function linksCsv(header: string[], list: Assignment[]): string {
  const rows = withLinks(list).map((a) => [
    a.full_name,
    a.login,
    a.training_group ?? '',
    `${formatInZone(a.ends_at, a.time_zone)} (${a.time_zone})`,
    a.link?.url ?? '',
  ])
  return '﻿' + [header, ...rows].map((r) => r.map(cell).join(';')).join('\r\n') + '\r\n'
}

export function downloadCsv(name: string, content: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

/** Поиск в списке подбора: по ФИО, логину, табельному номеру и должности. */
export function matchCandidate(c: Candidate, q: string, department: string | undefined): boolean {
  if (department !== undefined && c.department !== department) return false
  const needle = q.trim().toLowerCase()
  if (!needle) return true
  return [c.full_name, c.login, c.personnel_no, c.position].some((v) => v?.toLowerCase().includes(needle))
}
