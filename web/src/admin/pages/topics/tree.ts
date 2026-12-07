// Дерево тем из плоского списка GET /topics (FR-PT-2, решение 72).
import type { Topic } from '@shared/api'

export interface TreeRow {
  topic: Topic
  depth: number
  /** В архиве одна из тем выше. */
  archivedByParent: boolean
  /** Вопросов в теме и всех её подтемах. */
  subtreeTotal: number
  subtreeActive: number
}

/** Строки дерева в порядке обхода: родитель, затем его подтемы по названию (как в API). */
export function buildTree(items: Topic[]): TreeRow[] {
  const ids = new Set(items.map((t) => t.id))
  const children = new Map<number | null, Topic[]>()
  for (const t of items) {
    // Родитель другого владельца или не пришедший в списке — тема показывается в корне.
    const parent = t.parent_id !== null && ids.has(t.parent_id) ? t.parent_id : null
    children.set(parent, [...(children.get(parent) ?? []), t])
  }
  const rows: TreeRow[] = []
  const walk = (parent: number | null, depth: number, archived: boolean): [number, number] => {
    let total = 0
    let active = 0
    for (const t of children.get(parent) ?? []) {
      const row: TreeRow = { topic: t, depth, archivedByParent: archived, subtreeTotal: 0, subtreeActive: 0 }
      rows.push(row)
      const [ct, ca] = walk(t.id, depth + 1, archived || !t.is_active)
      row.subtreeTotal = t.questions_total + ct
      row.subtreeActive = t.questions_active + ca
      total += row.subtreeTotal
      active += row.subtreeActive
    }
    return [total, active]
  }
  walk(null, 0, false)
  return rows
}

/** Тема и все её подтемы: их нельзя выбрать новым родителем (FR-PT-1a). */
export function subtreeIds(items: Topic[], id: number): Set<number> {
  const result = new Set([id])
  let grew = true
  while (grew) {
    grew = false
    for (const t of items) {
      if (t.parent_id !== null && result.has(t.parent_id) && !result.has(t.id)) {
        result.add(t.id)
        grew = true
      }
    }
  }
  return result
}

/** Показывать ли строку: архивные скрыты, пока не включён показ архива (FR-ARC-1). */
export function visibleRow(r: TreeRow, showArchived: boolean): boolean {
  return showArchived || (r.topic.is_active && !r.archivedByParent)
}
