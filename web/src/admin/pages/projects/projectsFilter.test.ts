import { describe, expect, it } from 'vitest'

import { parseProjectsFilter, projectsHref } from './projectsFilter'

describe('фильтры списка проектов', () => {
  it('по умолчанию — действующие проекты всех клиентов', () => {
    expect(parseProjectsFilter('')).toEqual({ client: 'all', status: 'active', q: '' })
    expect(parseProjectsFilter('client=x&status=?')).toEqual({ client: 'all', status: 'active', q: '' })
    expect(projectsHref({ client: 'all', status: 'active', q: '' })).toBe('/projects')
  })

  it('сохраняются в адресе и читаются обратно', () => {
    for (const filter of [
      { client: 7, status: undefined, q: 'ЗУП 3' },
      { client: 'all', status: 'archived', q: '' },
    ] as const) {
      expect(parseProjectsFilter(projectsHref(filter).split('?')[1] ?? '')).toEqual(filter)
    }
  })
})
