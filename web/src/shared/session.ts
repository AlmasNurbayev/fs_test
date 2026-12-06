// Текущий пользователь и выход. Сессия — в httpOnly cookie, фронтенд о токене не знает.
import { MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, ApiError, unwrap, type Me } from './api'

export const meKey = ['me'] as const

/** null — не вошёл. */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async (): Promise<Me | null> => {
      try {
        return await unwrap(api.GET('/me'))
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
    staleTime: 60_000,
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => unwrap(api.POST('/auth/logout')),
    // Профиль обнуляется, а не удаляется: на него подписано приложение, и после удаления
    // (qc.clear) подписка осталась бы на старом запросе — экран входа не показался бы.
    // Остальные данные прошлого пользователя убираются из кеша.
    onSettled: () => {
      qc.setQueryData(meKey, null)
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== meKey[0] })
    },
  })
}

/**
 * QueryClient обоих интерфейсов. Сессию отозвали или пароль сбросили — запрос вернёт 401
 * или password_change_required: профиль перечитывается, и приложение само покажет вход
 * или смену пароля. Ошибки 4xx не повторяются.
 */
export function createQueryClient(): QueryClient {
  const onError = (err: unknown) => {
    if (!(err instanceof ApiError)) return
    if (err.status === 401) client.setQueryData(meKey, null)
    if (err.code === 'password_change_required') void client.invalidateQueries({ queryKey: meKey })
  }
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        retry: (count, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && count < 2,
        refetchOnWindowFocus: false,
      },
    },
  })
  return client
}
