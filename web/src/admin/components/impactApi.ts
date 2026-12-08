// Запрос предупреждения о нехватке вопросов перед отключением (FR-Q-10).
import { api, unwrap, type DisableImpact } from '@shared/api'

/** clientId — отключение только для клиента, без него — для всех. */
export function fetchImpact(questionIds: number[], clientId?: number) {
  return unwrap(api.POST('/questions/disable-impact', { body: { question_ids: questionIds, client_id: clientId } }))
}

export const hasImpact = (i: DisableImpact) => i.tests.length > 0 || i.other_tests > 0
