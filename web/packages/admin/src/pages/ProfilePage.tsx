import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Flex, Popconfirm } from 'antd'

import { api, unwrap } from '@fs/shared/api'
import { errorText } from '@fs/shared/errors'

import { ChangePasswordForm } from '../components/ChangePasswordForm'
import { SessionsTable } from '../components/SessionsTable'
import { useI18n } from '../i18n'

const mySessionsKey = ['my-sessions'] as const

/** Свой пароль и свои сессии (FR-AU-7). */
export default function ProfilePage() {
  const { t, tryT } = useI18n()
  const { message } = App.useApp()
  const qc = useQueryClient()
  const sessions = useQuery({ queryKey: mySessionsKey, queryFn: () => unwrap(api.GET('/auth/sessions')) })
  const onError = (err: unknown) => message.error(errorText(err, tryT))
  const revoke = useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/auth/sessions/{sessionId}', { params: { path: { sessionId: id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: mySessionsKey }),
    onError,
  })
  const revokeOthers = useMutation({
    mutationFn: () => unwrap(api.POST('/auth/sessions/revoke-others')),
    onSuccess: (r) => {
      message.success(t('sessions.revoked', { count: r.revoked }))
      return qc.invalidateQueries({ queryKey: mySessionsKey })
    },
    onError,
  })
  const others = (sessions.data?.items ?? []).filter((s) => !s.current).length

  return (
    <Flex vertical gap="large">
      <Card
        title={t('sessions.my')}
        extra={
          <Popconfirm title={t('sessions.revokeOthers')} okText={t('common.yes')} cancelText={t('common.no')} onConfirm={() => revokeOthers.mutate()}>
            <Button danger disabled={others === 0} loading={revokeOthers.isPending}>
              {t('sessions.revokeOthers')}
            </Button>
          </Popconfirm>
        }
      >
        <SessionsTable
          items={sessions.data?.items ?? []}
          loading={sessions.isLoading}
          onRevoke={(id) => revoke.mutate(id)}
          revoking={revoke.isPending ? revoke.variables : null}
        />
      </Card>
      <Card title={t('password.title')} className="fs-narrow-card">
        <ChangePasswordForm onDone={() => message.success(t('password.changed'))} />
      </Card>
    </Flex>
  )
}
