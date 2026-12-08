import { describe, expect, it } from 'vitest'

import type { Assignment, Candidate } from '@shared/api'

import { assignmentsHref, formatInZone, linksCsv, linksText, matchCandidate, parseAssignmentsFilter } from './assignmentUtils'

const assignment = (change: Partial<Assignment>): Assignment =>
  ({
    full_name: 'Иванов Иван',
    login: 'ivanov.ii',
    training_group: null,
    ends_at: '2026-12-20T13:00:00Z',
    time_zone: 'Asia/Almaty',
    link: { url: 'https://t.example.kz/link#abc' },
    ...change,
  }) as Assignment

describe('назначения', () => {
  it('срок — в поясе назначения (FR-AS-2)', () => {
    expect(formatInZone('2026-12-20T13:00:00Z', 'Asia/Almaty')).toBe('20.12.2026, 18:00')
  })

  it('фильтр хранится в адресе', () => {
    const f = { test: 7, client: 'all' as const, status: 'expired' as const, group: 'Группа 1', q: '' }
    expect(parseAssignmentsFilter(assignmentsHref(f).split('?')[1] ?? '')).toEqual(f)
    expect(parseAssignmentsFilter('status=wrong&test=-1')).toMatchObject({ status: undefined, test: undefined })
  })

  it('в рассылку попадают только действующие ссылки', () => {
    const list = [assignment({}), assignment({ full_name: 'Без ссылки', link: null })]
    expect(linksText(list)).toBe('Иванов Иван\thttps://t.example.kz/link#abc')
    expect(linksCsv(['ФИО'], list)).not.toContain('Без ссылки')
  })

  it('CSV не даёт Excel выполнить формулу', () => {
    const csv = linksCsv(['ФИО'], [assignment({ full_name: '=1+1', training_group: 'Группа "А"' })])
    expect(csv).toContain(`"'=1+1"`)
    expect(csv).toContain('"Группа ""А"""')
  })

  it('поиск и подразделение при подборе (FR-AS-1)', () => {
    const c = { full_name: 'Иванов Иван', login: 'ivanov.ii', personnel_no: '007', position: 'Бухгалтер', department: 'Расчёты' } as Candidate
    expect(matchCandidate(c, 'бухг', undefined)).toBe(true)
    expect(matchCandidate(c, '007', 'Расчёты')).toBe(true)
    expect(matchCandidate(c, '', 'Кадры')).toBe(false)
  })
})
