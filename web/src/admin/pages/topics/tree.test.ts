import { describe, expect, it } from 'vitest'

import type { Topic } from '@shared/api'

import { buildTree, subtreeIds, visibleRow } from './tree'

function topic(id: number, parent: number | null, total = 0, active = total, isActive = true): Topic {
  return {
    id,
    parent_id: parent,
    owner_client_id: null,
    owner_name: null,
    name: `Т${id}`,
    name_kk: null,
    description: null,
    is_active: isActive,
    questions_total: total,
    questions_active: active,
    created_at: '',
    updated_at: '',
  }
}

describe('buildTree', () => {
  const items = [topic(1, null, 1), topic(2, 1, 2, 1, false), topic(3, 2, 4), topic(4, null)]
  const rows = buildTree(items)

  it('обходит дерево: родитель, затем подтемы', () => {
    expect(rows.map((r) => [r.topic.id, r.depth])).toEqual([[1, 0], [2, 1], [3, 2], [4, 0]])
  })

  it('считает вопросы с подтемами (FR-PT-3)', () => {
    expect(rows[0]).toMatchObject({ subtreeTotal: 7, subtreeActive: 6 })
  })

  it('подтема архивной темы — в архиве через родителя (решение 72)', () => {
    expect(rows.map((r) => r.archivedByParent)).toEqual([false, false, true, false])
    expect(rows.filter((r) => visibleRow(r, false)).map((r) => r.topic.id)).toEqual([1, 4])
  })

  it('тема с неизвестным родителем — в корне', () => {
    expect(buildTree([topic(5, 99)])[0]?.depth).toBe(0)
  })
})

describe('subtreeIds', () => {
  it('тема и все её подтемы', () => {
    const items = [topic(1, null), topic(2, 1), topic(3, 2), topic(4, null)]
    expect([...subtreeIds(items, 1)].sort()).toEqual([1, 2, 3])
  })
})
