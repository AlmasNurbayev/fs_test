import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Card, Typography } from 'antd'
import { useForm } from 'react-hook-form'

import { api, unwrap } from '@fs/shared/api'
import { errorText } from '@fs/shared/errors'
import { loginSchema, type LoginForm } from '@fs/shared/schemas'
import { meKey } from '@fs/shared/session'

import { PasswordField, TextField } from '../form/fields'
import { useI18n } from '../i18n'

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
    <div className="fs-center">
      <Card className="fs-auth-card">
        <Typography.Title level={3}>{t('login.title')}</Typography.Title>
        <Typography.Paragraph type="secondary">{t('app.title')}</Typography.Paragraph>
        <form noValidate onSubmit={handleSubmit((v) => login.mutate(v))}>
          <TextField control={control} name="login" label={t('login.login')} autoComplete="username" required />
          <PasswordField control={control} name="password" label={t('login.password')} autoComplete="current-password" required />
          {login.isError && <Alert className="fs-form-alert" type="error" title={errorText(login.error, tryT)} showIcon />}
          <Button type="primary" htmlType="submit" block loading={login.isPending}>
            {t('login.submit')}
          </Button>
        </form>
      </Card>
    </div>
  )
}
