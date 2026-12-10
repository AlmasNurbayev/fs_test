import { useEffect } from 'react'
import { Route, Switch, useLocation } from 'wouter'

import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { ErrorBox } from './components/ui'
import { saveLang, useI18n } from './i18n'
import { AssignmentPage } from './pages/AssignmentPage'
import { AttemptPage } from './pages/AttemptPage'
import { ChangePasswordPage } from './pages/ChangePasswordPage'
import { HomePage } from './pages/HomePage'
import { LinkPage } from './pages/LinkPage'
import { LoginPage } from './pages/LoginPage'
import { ResultPage } from './pages/ResultPage'
import { MyResultsPage } from './pages/MyResultsPage'

export function App() {
  const { t, tryT, setLang } = useI18n()
  const me = useMe()
  const [path] = useLocation()
  const profileLang = me.data?.preferred_lang

  // После входа язык берётся из профиля (FR-LANG-8).
  useEffect(() => {
    if (profileLang) {
      setLang(profileLang)
      saveLang(profileLang)
    }
  }, [profileLang, setLang])

  // Ссылка открывается и без входа, и поверх другой сессии этого браузера (FR-AS-4).
  if (path === '/link') return <LinkPage />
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
      <Route path="/assignments/:id">{(params) => <AssignmentPage me={user} id={Number(params.id)} />}</Route>
      <Route path="/attempts/:id/result">{(params) => <ResultPage me={user} id={Number(params.id)} />}</Route>
      <Route path="/results">
        <MyResultsPage />
      </Route>
      <Route path="/attempts/:id">{(params) => <AttemptPage id={Number(params.id)} />}</Route>
      <Route>
        <HomePage me={user} />
      </Route>
    </Switch>
  )
}
