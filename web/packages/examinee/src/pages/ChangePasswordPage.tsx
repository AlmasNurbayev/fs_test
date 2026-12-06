import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'

import { api, isApiError, unwrap } from '@fs/shared/api'
import { errorText, fieldText } from '@fs/shared/errors'
import { changePasswordSchema, type ChangePasswordForm } from '@fs/shared/schemas'
import { meKey, useLogout } from '@fs/shared/session'

import { Button, Card, ErrorBox, Field } from '../components/ui'
import { useI18n } from '../i18n'

/** Обязательная смена пароля, заданного не самим пользователем (FR-AU-8). */
export function ChangePasswordPage() {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const logout = useLogout()
  const { register, handleSubmit, formState, setError } = useForm<ChangePasswordForm>({
    resolver: zodResolver(changePasswordSchema),
    defaultValues: { current_password: '', new_password: '', confirm: '' },
  })
  const change = useMutation({
    mutationFn: (v: ChangePasswordForm) =>
      unwrap(api.PUT('/me/password', { body: { current_password: v.current_password, new_password: v.new_password } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: meKey }),
    onError: (e) => {
      if (isApiError(e, 'wrong_password')) setError('current_password', { message: 'error.wrong_password' })
      if (isApiError(e)) {
        const min = e.detailNumber('min_length')
        for (const [name, code] of Object.entries(e.fields)) {
          if (name === 'new_password') setError('new_password', { message: fieldText(code, tryT, { min: min ?? '' }) })
        }
      }
    },
  })
  const err = (name: keyof ChangePasswordForm) => {
    const m = formState.errors[name]?.message
    return m ? (tryT(m) ?? fieldText(m, tryT)) : undefined
  }
  const showError = change.isError && !isApiError(change.error, 'wrong_password') && !isApiError(change.error, 'validation_failed')

  return (
    <main className="ui-page ui-page--center">
      <Card narrow>
        <h1>{t('password.title')}</h1>
        <p>{t('password.forcedHint')}</p>
        <form noValidate onSubmit={handleSubmit((v) => change.mutate(v))}>
          <Field label={t('password.current')} password autoComplete="current-password" error={err('current_password')} {...register('current_password')} />
          <Field label={t('password.new')} password autoComplete="new-password" error={err('new_password')} {...register('new_password')} />
          <Field label={t('password.confirm')} password autoComplete="new-password" error={err('confirm')} {...register('confirm')} />
          {showError && <ErrorBox>{errorText(change.error, tryT)}</ErrorBox>}
          <Button type="submit" loading={change.isPending}>
            {t('password.submit')}
          </Button>
        </form>
        <Button variant="link" onClick={() => logout.mutate()}>
          {t('nav.logout')}
        </Button>
      </Card>
    </main>
  )
}
