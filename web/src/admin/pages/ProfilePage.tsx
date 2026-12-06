import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { ChangePasswordForm } from '../components/ChangePasswordForm'
import { SessionsTable } from '../components/SessionsTable'
import { useI18n } from '../i18n'
import { Card } from '../ui/Card'
import { ConfirmButton } from '../ui/overlays'
import { toast } from '../ui/toast'

const mySessionsKey = ['my-sessions'] as const

/** Свой пароль и свои сессии (FR-AU-7). */
export default function ProfilePage() {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const sessions = useQuery({ queryKey: mySessionsKey, queryFn: () => unwrap(api.GET('/auth/sessions')) })
  const onError = (err: unknown) => toast.error(errorText(err, tryT))
  const revoke = useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/auth/sessions/{sessionId}', { params: { path: { sessionId: id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: mySessionsKey }),
    onError,
  })
  const revokeOthers = useMutation({
    mutationFn: () => unwrap(api.POST('/auth/sessions/revoke-others')),
    onSuccess: (r) => {
      toast.success(t('sessions.revoked', { count: r.revoked }))
      return qc.invalidateQueries({ queryKey: mySessionsKey })
    },
    onError,
  })
  const others = (sessions.data?.items ?? []).filter((s) => !s.current).length

  return (
    <>
      <Card
        title={t('sessions.my')}
        extra={
          <ConfirmButton question={t('sessions.revokeOthersConfirm')} onConfirm={() => revokeOthers.mutate()} disabled={others === 0} loading={revokeOthers.isPending}>
            {t('sessions.revokeOthers')}
          </ConfirmButton>
        }
      >
        <SessionsTable
          label={t('sessions.my')}
          items={sessions.data?.items ?? []}
          loading={sessions.isLoading}
          onRevoke={(id) => revoke.mutate(id)}
          revoking={revoke.isPending ? revoke.variables : null}
        />
      </Card>
      <Card title={t('password.title')} narrow>
        <ChangePasswordForm onDone={() => toast.success(t('password.changed'))} />
      </Card>
    </>
  )
}
