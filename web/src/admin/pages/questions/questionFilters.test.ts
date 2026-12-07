import { describe, expect, it } from 'vitest'

import { apiQuery, defaultFilters, filtersToSearch, parseFilters } from './questionFilters'

describe('фильтры списка вопросов (FR-Q-5)', () => {
  it('переживают запись в адрес и обратно', () => {
    const f = parseFilters('owner=client:3&topic=7&subtopics=1&type=multi&difficulty=0&active=no&used=yes&q=отпуск&sort=id&page=2&size=100')
    expect(parseFilters(filtersToSearch(f))).toEqual(f)
    expect(apiQuery(f)).toMatchObject({
      owner: 'client:3',
      topic_id: 7,
      subtopics: true,
      difficulty: 0,
      is_active: false,
      used: true,
      limit: 100,
      offset: 100,
    })
  })

  it('отбрасывают мусор и не пишут в адрес значения по умолчанию', () => {
    const f = parseFilters('owner=x&topic=-1&type=free&difficulty=9&page=0&size=7&sort=name')
    expect(f).toEqual({ ...defaultFilters })
    expect(filtersToSearch(f)).toBe('')
    expect(filtersToSearch(f, { tab: 'questions' })).toBe('tab=questions')
  })

  it('в карточке темы тема и владелец берутся из неё', () => {
    expect(apiQuery(parseFilters('owner=org&topic=7'), 9)).toMatchObject({ owner: undefined, topic_id: 9, subtopics: undefined })
  })
})
