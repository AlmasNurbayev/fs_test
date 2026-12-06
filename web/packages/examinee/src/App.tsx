import { useEffect } from 'react'
import { Route, Switch } from 'wouter'

import { errorText } from '@fs/shared/errors'
import { useMe } from '@fs/shared/session'

import { ErrorBox } from './components/ui'
import { saveLang, useI18n } from './i18n'
import { ChangePasswordPage } from './pages/ChangePasswordPage'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'

export function App() {
  const { t, tryT, setLang } = useI18n()
  const me = useMe()
  const profileLang = me.data?.preferred_lang

  // После входа язык берётся из профиля (FR-LANG-8).
  useEffect(() => {
    if (profileLang) {
      setLang(profileLang)
      saveLang(profileLang)
    }
  }, [profileLang, setLang])

  if (me.isPending) return <main className="ui-page ui-page--center">{t('common.loading')}</main>
  if (me.isError) {
    return (
      <main className="ui-page ui-page--center">
        <ErrorBox>{errorText(me.error, tryT)}</ErrorBox>
      </main>
    )
  }
  if (!me.data) return <LoginPage />
  if (me.data.must_change_password) return <ChangePasswordPage />

  const user = me.data
  return (
    <Switch>
      <Route>
        <HomePage me={user} />
      </Route>
    </Switch>
  )
}
