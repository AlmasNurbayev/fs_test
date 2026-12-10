import { describe, expect, it } from 'vitest'

import { attemptsQuery, dayStart, exportHref, formatDuration, formatScore, hasOtherLang, inLang, parseResultsFilter, resultsHref, verdict, type ReviewQuestion } from './resultUtils'

describe('фильтр результатов в адресе (FR-R-1)', () => {
  it('разбирает и собирает обратно, отбрасывая мусор', () => {
    const f = parseResultsFilter('client=3&project=4&test=x&from=2026-12-01&to=1.12.2026&status=finished&result=failed&annulled=only&q=Иван')
    expect(f).toMatchObject({ client: 3, project: 4, test: undefined, from: '2026-12-01', to: '', status: 'finished', result: 'failed', annulled: 'only', q: 'Иван' })
    expect(parseResultsFilter(resultsHref(f).split('?')[1] ?? '')).toEqual(f)
    expect(resultsHref({})).toBe('/results')
  })

  it('период «по» включает весь день, итог и аннулированные — логическими параметрами', () => {
    const q = attemptsQuery(parseResultsFilter('from=2026-12-01&to=2026-12-01&result=passed&annulled=without'))
    expect(q.from).toBe(dayStart('2026-12-01'))
    expect(new Date(q.to ?? '').getTime() - new Date(q.from ?? '').getTime()).toBe(24 * 3600 * 1000)
    expect(q.passed).toBe(true)
    expect(q.annulled).toBe(false)
    expect(attemptsQuery(parseResultsFilter('')).annulled).toBeUndefined()
  })
})

describe('показ итогов', () => {
  it('длительность и баллы', () => {
    expect(formatDuration(null)).toBe('—')
    expect(formatDuration(45)).toBe('45 с')
    expect(formatDuration(750)).toBe('12 мин 30 с')
    expect(formatDuration(3900)).toBe('1 ч 05 мин')
    expect(formatScore(2.5)).toBe('2.5')
    expect(formatScore(null)).toBe('—')
  })

  it('итог: идёт, сдал, не сдал', () => {
    expect(verdict({ status: 'in_progress', passed: null })).toBe('in_progress')
    expect(verdict({ status: 'finished', passed: true })).toBe('passed')
    expect(verdict({ status: 'finished', passed: false })).toBe('failed')
  })
})

describe('язык детализации (FR-LANG-7)', () => {
  const q = (text: string | null, text_kk: string | null) => ({ text, text_kk }) as ReviewQuestion
  it('другой язык есть, если хоть у одного вопроса есть текст на нём', () => {
    expect(hasOtherLang([q('Вопрос', null)], 'ru')).toBe(false)
    expect(hasOtherLang([q('Вопрос', null), q('Вопрос', 'Сұрақ')], 'ru')).toBe(true)
    expect(hasOtherLang([q(null, 'Сұрақ')], 'kk')).toBe(false)
  })
  it('без перевода — текст на другом языке с пометкой', () => {
    expect(inLang('Вопрос', null, 'kk')).toEqual({ text: 'Вопрос', fallback: true })
    expect(inLang('Вопрос', 'Сұрақ', 'kk')).toEqual({ text: 'Сұрақ', fallback: false })
  })
})

describe('адрес выгрузки (FR-RE-1)', () => {
  it('пишет только заданные параметры и формат', () => {
    expect(exportHref('/reports/examinees/3', { project_id: 5, from: undefined, to: '' }, 'xlsx')).toBe('/api/v1/reports/examinees/3/export?project_id=5&format=xlsx')
    expect(exportHref('/attempts/7', {}, 'pdf')).toBe('/api/v1/attempts/7/export?format=pdf')
  })
})
