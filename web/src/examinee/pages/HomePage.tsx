import { useMutation } from '@tanstack/react-query'

import { api, unwrap, type Me } from '@shared/api'
import { useLogout } from '@shared/session'

import { Button, Card, LangSwitch } from '../components/ui'
import { saveLang, useI18n, type Lang } from '../i18n'

/** «Мои тестирования» — список назначений появится на этапе 4. */
export function HomePage({ me }: { me: Me }) {
  const { t } = useI18n()
  const logout = useLogout()
  const prefs = useMutation({ mutationFn: (lang: Lang) => unwrap(api.PUT('/me/preferences', { body: { lang } })) })

  return (
    <div className="ui-page">
      <header className="ui-header">
        <span className="ui-header__title">{t('app.title')}</span>
        <LangSwitch
          onChange={(l) => {
            saveLang(l)
            prefs.mutate(l)
          }}
        />
        <Button variant="secondary" onClick={() => logout.mutate()} loading={logout.isPending}>
          {t('nav.logout')}
        </Button>
      </header>
      <main className="ui-main">
        <Card>
          <h1>{t('home.title')}</h1>
          <p>{t('home.greeting', { name: me.full_name })}</p>
          <p className="ui-muted">{t('home.empty')}</p>
        </Card>
      </main>
    </div>
  )
}
