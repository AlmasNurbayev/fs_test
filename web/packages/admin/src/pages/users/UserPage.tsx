import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Flex, Popconfirm, Result, Skeleton, Typography } from 'antd'
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link } from 'wouter'

import { api, isApiError, STAFF_ROLES, unwrap, type StaffRole, type User } from '@fs/shared/api'
import { errorText } from '@fs/shared/errors'
import { formatDateTime } from '@fs/shared/format'
import { emailOrNull, userUpdateSchema, type UserUpdateForm } from '@fs/shared/schemas'

import { OneTimePassword } from '../../components/OneTimePassword'
import { SessionsTable } from '../../components/SessionsTable'
import { CheckboxGroupField, SwitchField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { roleOptions } from './roleOptions'
import { RoleTags } from './roles'

function isStaffUser(u: User): boolean {
  return u.roles.every((r) => (STAFF_ROLES as readonly string[]).includes(r))
}

function toForm(u: User): UserUpdateForm {
  return {
    full_name: u.full_name,
    email: u.email ?? '',
    roles: u.roles.filter((r): r is StaffRole => (STAFF_ROLES as readonly string[]).includes(r)),
    is_active: u.is_active,
  }
}

/** Карточка пользователя: правка, сброс пароля, сессии (FR-AU-5, FR-AU-7, FR-AU-8). */
export default function UserPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const user = useQuery({
    queryKey: ['users', id],
    queryFn: () => unwrap(api.GET('/users/{userId}', { params: { path: { userId: id } } })),
  })

  if (user.isLoading) return <Skeleton active />
  if (user.isError || !user.data) {
    return (
      <Result
        status={isApiError(user.error, 'not_found') ? '404' : 'error'}
        title={errorText(user.error, tryT)}
        extra={<Link href="/users">{t('common.back')}</Link>}
      />
    )
  }
  const u = user.data
  return (
    <Flex vertical gap="large">
      <Card
        title={t('user.editTitle', { login: u.login })}
        extra={<Link href="/users">{t('common.back')}</Link>}
      >
        <Typography.Paragraph type="secondary">
          {t('user.createdAt', { at: formatDateTime(u.created_at) })} · {t('user.lastLogin', { at: formatDateTime(u.last_login_at) })}
        </Typography.Paragraph>
        {isStaffUser(u) ? (
          <EditUserForm key={u.updated_at} user={u} />
        ) : (
          <>
            <RoleTags roles={u.roles} />
            <Alert className="fs-form-alert" type="info" showIcon title={t('user.notStaff')} />
          </>
        )}
      </Card>
      {isStaffUser(u) && <ResetPasswordCard userId={u.id} />}
      <UserSessionsCard userId={u.id} />
    </Flex>
  )
}

function EditUserForm({ user }: { user: User }) {
  const { t, tryT } = useI18n()
  const { message } = App.useApp()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<UserUpdateForm>({
    resolver: zodResolver(userUpdateSchema),
    defaultValues: toForm(user),
  })
  useEffect(() => reset(toForm(user)), [user, reset])

  const save = useMutation({
    mutationFn: (v: UserUpdateForm) =>
      unwrap(
        api.PUT('/users/{userId}', {
          params: { path: { userId: user.id } },
          body: {
            full_name: v.full_name,
            email: emailOrNull(v.email),
            roles: v.roles,
            is_active: v.is_active,
            // Привязка к клиентам меняется в разделе клиентов (этап 1); здесь — сохраняется как есть.
            client_ids: v.roles.includes('manager') ? user.client_ids : [],
          },
        }),
      ),
    onSuccess: async (u) => {
      qc.setQueryData(['users', user.id], u)
      await qc.invalidateQueries({ queryKey: ['users'], exact: false })
      message.success(t('common.saved'))
    },
    onError: (err) => applyServerErrors(err, setError, ['full_name', 'email', 'roles', 'is_active'], tryT),
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <TextField control={control} name="full_name" label={t('user.fullName')} autoComplete="off" required />
      <TextField control={control} name="email" label={t('user.email')} autoComplete="off" />
      <CheckboxGroupField
        control={control}
        name="roles"
        label={t('user.roles')}
        options={roleOptions(tryT)}
        hint={user.client_ids.length > 0 ? t('user.clientsBound', { count: user.client_ids.length }) : t('user.clientsHint')}
        required
      />
      <SwitchField control={control} name="is_active" label={t('user.active')} />
      {showAlert && <Alert className="fs-form-alert" type="error" showIcon title={errorText(save.error, tryT)} />}
      <Button type="primary" htmlType="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

function ResetPasswordCard({ userId }: { userId: number }) {
  const { t, tryT } = useI18n()
  const { message } = App.useApp()
  const qc = useQueryClient()
  const [generated, setGenerated] = useState<string | null>(null)
  const reset = useMutation({
    mutationFn: () => unwrap(api.PUT('/users/{userId}/password', { params: { path: { userId } }, body: {} })),
    onSuccess: async (r) => {
      setGenerated(r.generated_password ?? null)
      message.success(t('user.resetDone'))
      await qc.invalidateQueries({ queryKey: ['users'] })
    },
    onError: (err) => message.error(errorText(err, tryT)),
  })
  return (
    <Card title={t('user.password')}>
      {generated ? (
        <OneTimePassword password={generated} />
      ) : (
        <Popconfirm title={t('user.resetConfirm')} okText={t('common.yes')} cancelText={t('common.no')} onConfirm={() => reset.mutate()}>
          <Button danger loading={reset.isPending}>
            {t('user.resetPassword')}
          </Button>
        </Popconfirm>
      )}
    </Card>
  )
}

function UserSessionsCard({ userId }: { userId: number }) {
  const { t, tryT } = useI18n()
  const { message } = App.useApp()
  const qc = useQueryClient()
  const key = ['users', userId, 'sessions']
  const sessions = useQuery({
    queryKey: key,
    queryFn: () => unwrap(api.GET('/users/{userId}/sessions', { params: { path: { userId } } })),
  })
  const onError = (err: unknown) => message.error(errorText(err, tryT))
  const revoke = useMutation({
    mutationFn: (sessionId: number) =>
      unwrap(api.DELETE('/users/{userId}/sessions/{sessionId}', { params: { path: { userId, sessionId } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
    onError,
  })
  const revokeAll = useMutation({
    mutationFn: () => unwrap(api.DELETE('/users/{userId}/sessions', { params: { path: { userId } } })),
    onSuccess: (r) => {
      message.success(t('sessions.revoked', { count: r.revoked }))
      return qc.invalidateQueries({ queryKey: key })
    },
    onError,
  })
  const items = sessions.data?.items ?? []
  return (
    <Card
      title={t('sessions.title')}
      extra={
        <Popconfirm title={t('sessions.revokeAllConfirm')} okText={t('common.yes')} cancelText={t('common.no')} onConfirm={() => revokeAll.mutate()}>
          <Button danger disabled={items.length === 0} loading={revokeAll.isPending}>
            {t('sessions.revokeAll')}
          </Button>
        </Popconfirm>
      }
    >
      <SessionsTable
        items={items}
        loading={sessions.isLoading}
        onRevoke={(id) => revoke.mutate(id)}
        revoking={revoke.isPending ? revoke.variables : null}
      />
    </Card>
  )
}
