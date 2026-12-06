// Ошибки полей от сервера ({ details: { fields: { поле: код } } }) — в поля формы RHF.
import type { FieldPath, FieldValues, UseFormSetError } from 'react-hook-form'

import { isApiError } from '@fs/shared/api'
import { fieldText } from '@fs/shared/errors'

type TryT = (key: string, vars?: Record<string, string | number>) => string | undefined

/** Раскладывает ошибки полей по форме; true — хотя бы одна ошибка попала в известное поле. */
export function applyServerErrors<T extends FieldValues>(
  err: unknown,
  setError: UseFormSetError<T>,
  fields: readonly FieldPath<T>[],
  tryT: TryT,
): boolean {
  if (!isApiError(err)) return false
  const min = err.detailNumber('min_length')
  let applied = false
  for (const [name, code] of Object.entries(err.fields)) {
    if ((fields as readonly string[]).includes(name)) {
      setError(name as FieldPath<T>, { type: 'server', message: fieldText(code, tryT, { min: min ?? '' }) })
      applied = true
    }
  }
  return applied
}
