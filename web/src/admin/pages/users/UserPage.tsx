import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { Link } from 'wouter'

import { api, isApiError, STAFF_ROLES, unwrap, type StaffRole, type User } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { emailOrNull, userUpdateSchema, type UserUpdateForm } from '@shared/schemas'

import { ManagerClients } from '../../components/ManagerClients'
import { OneTimePassword } from '../../components/OneTimePassword'
import { SessionsTable } from '../../components/SessionsTable'
import { CheckboxGroupField, SwitchField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { toast } from '../../ui/toast'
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

  if (user.isLoading) return <Loading label={t('common.loading')} />
  if (user.isError || !user.data) {
    return (
      <Result
        title={errorText(user.error, tryT)}
        actions={
          <Link href="/users" className="ui-link">
            {t('common.back')}
          </Link>
        }
      />
    )
  }
  const u = user.data
  return (
    <>
      <Card
        title={t('user.editTitle', { login: u.login })}
        extra={
          <Link href="/users" className="ui-link">
            {t('common.back')}
          </Link>
        }
      >
        <p className="ui-muted">
          {t('user.createdAt', { at: formatDateTime(u.created_at) })} · {t('user.lastLogin', { at: formatDateTime(u.last_login_at) })}
        </p>
        {isStaffUser(u) ? (
          <EditUserForm key={u.updated_at} user={u} />
        ) : (
          <>
            <RoleTags roles={u.roles} />
            <Alert tone="info" title={t('user.notStaff')} />
          </>
        )}
      </Card>
      {isStaffUser(u) && <ResetPasswordCard userId={u.id} />}
      <UserSessionsCard userId={u.id} />
    </>
  )
}

function EditUserForm({ user }: { user: User }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<UserUpdateForm>({
    resolver: zodResolver(userUpdateSchema),
    defaultValues: toForm(user),
  })
  useEffect(() => reset(toForm(user)), [user, reset])
  // Привязка к клиентам — только у менеджера (FR-ROLE-2); при снятии роли не отправляется.
  const [clientIds, setClientIds] = useState(user.client_ids)
  const isManager = useWatch({ control, name: 'roles' }).includes('manager')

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
            client_ids: v.roles.includes('manager') ? clientIds : [],
          },
        }),
      ),
    onSuccess: async (u) => {
      qc.setQueryData(['users', user.id], u)
      await qc.invalidateQueries({ queryKey: ['users'], exact: false })
      toast.success(t('common.saved'))
    },
    onError: (err) => applyServerErrors(err, setError, ['full_name', 'email', 'roles', 'is_active'], tryT),
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')
  // client_ids — не поле формы: ошибку привязки (несуществующий клиент) показываем отдельно.
  const clientsError = isApiError(save.error, 'validation_failed') ? save.error.fields.client_ids : undefined

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <TextField control={control} name="full_name" label={t('user.fullName')} autoComplete="off" required />
      <TextField control={control} name="email" label={t('user.email')} autoComplete="off" />
      <CheckboxGroupField
        control={control}
        name="roles"
        label={t('user.roles')}
        options={roleOptions(tryT)}
        required
      />
      {isManager && <ManagerClients value={clientIds} onChange={setClientIds} />}
      {clientsError && <Alert tone="error" title={fieldText(clientsError, tryT)} />}
      <SwitchField control={control} name="is_active" label={t('user.active')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

function ResetPasswordCard({ userId }: { userId: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [generated, setGenerated] = useState<string | null>(null)
  const reset = useMutation({
    mutationFn: () => unwrap(api.PUT('/users/{userId}/password', { params: { path: { userId } }, body: {} })),
    onSuccess: async (r) => {
      setGenerated(r.generated_password ?? null)
      toast.success(t('user.resetDone'))
      await qc.invalidateQueries({ queryKey: ['users'] })
    },
    onError: (err) => toast.error(errorText(err, tryT)),
  })
  return (
    <Card title={t('user.password')}>
      {generated ? (
        <OneTimePassword password={generated} />
      ) : (
        <ConfirmButton question={t('user.resetConfirm')} onConfirm={() => reset.mutate()} loading={reset.isPending}>
          {t('user.resetPassword')}
        </ConfirmButton>
      )}
    </Card>
  )
}

function UserSessionsCard({ userId }: { userId: number }) {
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
