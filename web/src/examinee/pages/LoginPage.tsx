import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'

import { api, unwrap } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { loginSchema, type LoginForm } from '@shared/schemas'
import { meKey } from '@shared/session'

import { Logo } from '../components/Logo'
import { Button, Card, ErrorBox, Field, LangSwitch } from '../components/ui'
import { saveLang, useI18n } from '../i18n'

export function LoginPage() {
  const { t, tryT, lang } = useI18n()
  const qc = useQueryClient()
  const { register, handleSubmit, formState } = useForm<LoginForm>({
    resolver: zodResolver(loginSchema),
    defaultValues: { login: '', password: '' },
  })
  const login = useMutation({
    mutationFn: async (body: LoginForm) => {
      const me = await unwrap(api.POST('/auth/login', { body }))
      // Язык, выбранный на экране входа, сохраняется в профиле (FR-LANG-6, FR-LANG-8).
      if (me.preferred_lang !== lang && !me.must_change_password) {
        await unwrap(api.PUT('/me/preferences', { body: { lang } }))
        return { ...me, preferred_lang: lang }
      }
      return me
    },
    onSuccess: (me) => qc.setQueryData(meKey, me),
  })
  const err = (name: keyof LoginForm) => {
    const m = formState.errors[name]?.message
    return m ? fieldText(m, tryT) : undefined
  }

  return (
    <main className="ui-page ui-page--center">
      <Card narrow>
        <Logo size="lg" />
        <div className="ui-card__head">
          <h1>{t('login.title')}</h1>
          <LangSwitch onChange={saveLang} />
        </div>
        <p className="ui-muted">{t('app.title')}</p>
        <form noValidate onSubmit={handleSubmit((v) => login.mutate(v))}>
          <Field label={t('login.login')} autoComplete="username" error={err('login')} {...register('login')} />
          <Field label={t('login.password')} password autoComplete="current-password" error={err('password')} {...register('password')} />
          {login.isError && <ErrorBox>{errorText(login.error, tryT)}</ErrorBox>}
          <Button type="submit" loading={login.isPending}>
            {t('login.submit')}
          </Button>
        </form>
        <p className="ui-muted ui-small">{t('login.linkHint')}</p>
      </Card>
    </main>
  )
}
