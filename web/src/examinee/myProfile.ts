import { useQuery } from '@tanstack/react-query'

import { api, unwrap } from '@shared/api'

/** Свой профиль для начальной страницы: ФИО, клиент, должность, подразделение (FR-AT-1). */
export function useMyProfile() {
  return useQuery({
    queryKey: ['my', 'profile'],
    queryFn: () => unwrap(api.GET('/me/profile')),
    staleTime: 5 * 60_000,
  })
}
