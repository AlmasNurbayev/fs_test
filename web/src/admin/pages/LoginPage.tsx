import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { loginSchema, type LoginForm } from '@shared/schemas'
import { meKey } from '@shared/session'

import { PasswordField, TextField } from '../form/fields'
import { useI18n } from '../i18n'
import { Button } from '../ui/Button'
import { StaffAuthFrame } from '../layout/StaffAuthFrame'
import { Alert } from '../ui/Card'

export function LoginPage() {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit } = useForm<LoginForm>({
    resolver: zodResolver(loginSchema),
    defaultValues: { login: '', password: '' },
  })
  const login = useMutation({
    mutationFn: (body: LoginForm) => unwrap(api.POST('/auth/login', { body })),
    onSuccess: (me) => qc.setQueryData(meKey, me),
  })

  return (
    <StaffAuthFrame
      footer={
        <>
          {t('login.examineeHint')} <a href="/">{t('login.examineeLink')}</a>
        </>
      }
    >
      <h1 className="fs-auth__title">{t('login.title')}</h1>
      <p className="ui-muted">{t('login.lead')}</p>
      <form noValidate onSubmit={handleSubmit((v) => login.mutate(v))}>
        <TextField control={control} name="login" label={t('login.login')} autoComplete="username" required />
        <PasswordField control={control} name="password" label={t('login.password')} autoComplete="current-password" required />
        {login.isError && <Alert tone="error" title={errorText(login.error, tryT)} />}
        <Button variant="primary" type="submit" loading={login.isPending}>
          {t('login.submit')}
        </Button>
      </form>
    </StaffAuthFrame>
  )
}
