import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Modal } from 'antd'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { api, isApiError, unwrap } from '@fs/shared/api'
import { errorText } from '@fs/shared/errors'
import { emailOrNull, userCreateSchema, type UserCreateForm } from '@fs/shared/schemas'

import { OneTimePassword } from '../../components/OneTimePassword'
import { CheckboxGroupField, PasswordField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { roleOptions } from './roleOptions'

const empty: UserCreateForm = { login: '', full_name: '', email: '', roles: [], password: '' }

/** Новый сотрудник организатора; пароль без ввода генерирует сервер (FR-AU-5, FR-AU-8). */
export function CreateUserModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [generated, setGenerated] = useState<string | null>(null)
  const { control, handleSubmit, setError, reset } = useForm<UserCreateForm>({
    resolver: zodResolver(userCreateSchema),
    defaultValues: empty,
  })
  const create = useMutation({
    mutationFn: (v: UserCreateForm) =>
      unwrap(
        api.POST('/users', {
          body: {
            login: v.login,
            full_name: v.full_name,
            email: emailOrNull(v.email),
            roles: v.roles,
            ...(v.password ? { password: v.password } : {}),
          },
        }),
      ),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ['users'] })
      if (r.generated_password) {
        setGenerated(r.generated_password)
      } else {
        close()
      }
    },
    onError: (err) => {
      applyServerErrors(err, setError, ['login', 'full_name', 'email', 'roles', 'password'], tryT)
      if (isApiError(err, 'already_exists')) setError('login', { type: 'server', message: t('error.already_exists') })
    },
  })

  function close() {
    reset(empty)
    create.reset()
    setGenerated(null)
    onClose()
  }

  const showAlert = create.isError && !isApiError(create.error, 'validation_failed') && !isApiError(create.error, 'already_exists')

  return (
    <Modal
      open={open}
      title={t('users.create')}
      onCancel={close}
      destroyOnHidden
      footer={
        generated
          ? [<Button key="close" type="primary" onClick={close}>{t('common.close')}</Button>]
          : [
              <Button key="cancel" onClick={close}>{t('common.cancel')}</Button>,
              <Button key="submit" type="primary" htmlType="submit" form="create-user" loading={create.isPending}>
                {t('common.create')}
              </Button>,
            ]
      }
    >
      {generated ? (
        <OneTimePassword password={generated} />
      ) : (
        <form id="create-user" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
          <TextField control={control} name="login" label={t('user.login')} hint={t('field.login_format')} autoComplete="off" required />
          <TextField control={control} name="full_name" label={t('user.fullName')} autoComplete="off" required />
          <TextField control={control} name="email" label={t('user.email')} autoComplete="off" />
          <CheckboxGroupField control={control} name="roles" label={t('user.roles')} options={roleOptions(tryT)} hint={t('user.clientsHint')} required />
          <PasswordField control={control} name="password" label={t('user.password')} hint={t('user.passwordHint')} autoComplete="new-password" />
          {showAlert && <Alert type="error" showIcon title={errorText(create.error, tryT)} />}
        </form>
      )}
    </Modal>
  )
}
