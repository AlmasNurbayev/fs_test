import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Button } from 'antd'
import { useForm } from 'react-hook-form'

import { api, isApiError, unwrap } from '@fs/shared/api'
import { errorText } from '@fs/shared/errors'
import { changePasswordSchema, type ChangePasswordForm as Form } from '@fs/shared/schemas'
import { meKey } from '@fs/shared/session'

import { PasswordField } from '../form/fields'
import { applyServerErrors } from '../form/serverErrors'
import { useI18n } from '../i18n'

/** Смена своего пароля; остальные сессии сервер завершает сам. */
export function ChangePasswordForm({ onDone }: { onDone?: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<Form>({
    resolver: zodResolver(changePasswordSchema),
    defaultValues: { current_password: '', new_password: '', confirm: '' },
  })
  const change = useMutation({
    mutationFn: (v: Form) =>
      unwrap(api.PUT('/me/password', { body: { current_password: v.current_password, new_password: v.new_password } })),
    onSuccess: async () => {
      reset()
      await qc.invalidateQueries({ queryKey: meKey })
      await qc.invalidateQueries({ queryKey: ['my-sessions'] })
      onDone?.()
    },
    onError: (err) => {
      applyServerErrors(err, setError, ['current_password', 'new_password'], tryT)
      if (isApiError(err, 'wrong_password')) {
        setError('current_password', { type: 'server', message: t('error.wrong_password') })
      }
    },
  })
  const showAlert = change.isError && !isApiError(change.error, 'validation_failed') && !isApiError(change.error, 'wrong_password')

  return (
    <form noValidate onSubmit={handleSubmit((v) => change.mutate(v))}>
      <PasswordField control={control} name="current_password" label={t('password.current')} autoComplete="current-password" required />
      <PasswordField control={control} name="new_password" label={t('password.new')} autoComplete="new-password" required />
      <PasswordField control={control} name="confirm" label={t('password.confirm')} autoComplete="new-password" required />
      {showAlert && <Alert className="fs-form-alert" type="error" title={errorText(change.error, tryT)} showIcon />}
      <Button type="primary" htmlType="submit" loading={change.isPending}>
        {t('password.submit')}
      </Button>
    </form>
  )
}
