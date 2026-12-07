import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../i18n'
import { Card } from '../ui/Card'
import { ConfirmButton } from '../ui/overlays'
import { toast } from '../ui/toast'
import { SessionsTable } from './SessionsTable'

/**
 * Сессии чужой учётной записи и их отзыв (FR-AU-7): администратор — любой, менеджер —
 * тестируемых своих клиентов (проверяет сервер).
 */
export function UserSessionsCard({ userId }: { userId: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const key = ['users', userId, 'sessions']
  const sessions = useQuery({
    queryKey: key,
    queryFn: () => unwrap(api.GET('/users/{userId}/sessions', { params: { path: { userId } } })),
  })
  const onError = (err: unknown) => toast.error(errorText(err, tryT))
  const revoke = useMutation({
    mutationFn: (sessionId: number) =>
      unwrap(api.DELETE('/users/{userId}/sessions/{sessionId}', { params: { path: { userId, sessionId } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
    onError,
  })
  const revokeAll = useMutation({
    mutationFn: () => unwrap(api.DELETE('/users/{userId}/sessions', { params: { path: { userId } } })),
    onSuccess: (r) => {
      toast.success(t('sessions.revoked', { count: r.revoked }))
      return qc.invalidateQueries({ queryKey: key })
    },
    onError,
  })
  const items = sessions.data?.items ?? []
  return (
    <Card
      title={t('sessions.title')}
      extra={
        <ConfirmButton question={t('sessions.revokeAllConfirm')} onConfirm={() => revokeAll.mutate()} disabled={items.length === 0} loading={revokeAll.isPending}>
          {t('sessions.revokeAll')}
        </ConfirmButton>
      }
    >
      <SessionsTable
        label={t('sessions.title')}
        items={items}
        loading={sessions.isLoading}
        onRevoke={(id) => revoke.mutate(id)}
        revoking={revoke.isPending ? revoke.variables : null}
      />
    </Card>
  )
}
