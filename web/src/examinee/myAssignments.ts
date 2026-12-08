import { useQuery } from '@tanstack/react-query'

import { api, unwrap, type Lang, type MyAssignment } from '@shared/api'

/** Свои назначения (FR-AT-1); сессии по ссылке сервер отдаёт только её назначение. */
export function useMyAssignments() {
  return useQuery({
    queryKey: ['my', 'assignments'],
    queryFn: async () => (await unwrap(api.GET('/me/assignments'))).items,
  })
}

/** Название и инструкция — на нужном языке, а если на нём не заполнены, на другом (FR-LANG-5). */
export function localized(ru: string | null, kk: string | null, lang: Lang): string {
  return (lang === 'kk' ? kk || ru : ru || kk) ?? ''
}

export const attemptsLeft = (a: MyAssignment) => Math.max(a.attempts_total - a.attempts_used, 0)
