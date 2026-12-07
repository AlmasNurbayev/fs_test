// Разбор отказа массового действия (`409 bulk_rejected`): какие вопросы помешали и почему.
import { isApiError } from '@shared/api'

export type BulkProblem = { id: number; code: string }

export function bulkProblems(err: unknown): BulkProblem[] {
  if (!isApiError(err, 'bulk_rejected')) return []
  const details = err.details as { items?: BulkProblem[] } | undefined
  return details?.items ?? []
}
