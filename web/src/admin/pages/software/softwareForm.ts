// Форма ПО из справочника (FR-PT-7).
import type { Software } from '@shared/api'
import type { SoftwareForm } from '@shared/schemas'

export const SOFTWARE_FIELDS = ['name', 'short_name'] as const

export function softwareToForm(s: Software): SoftwareForm {
  return { name: s.name, short_name: s.short_name, is_active: s.is_active }
}
