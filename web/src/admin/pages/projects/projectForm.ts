// Форма проекта клиента (FR-PT-1): поля и тело запроса.
import type { Project } from '@shared/api'
import { textOrNull, type ProjectForm } from '@shared/schemas'

export const PROJECT_FIELDS = ['code', 'name', 'description'] as const

export const emptyProject: ProjectForm = { code: '', name: '', description: '', is_active: true }

export function projectToForm(p: Project): ProjectForm {
  return { code: p.code, name: p.name, description: p.description ?? '', is_active: p.is_active }
}

/** Тело запроса без статуса: статус задаётся только при изменении. */
export function projectBody(v: ProjectForm) {
  return { code: v.code, name: v.name, description: textOrNull(v.description) }
}
