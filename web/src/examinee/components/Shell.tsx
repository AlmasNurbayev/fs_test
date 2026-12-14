import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link } from 'wouter'

import { api, unwrap, type Me } from '@shared/api'
import { meKey, useLogout } from '@shared/session'

import { saveLang, useI18n, type Lang } from '../i18n'
import { Logo } from './Logo'
import { Button, LangSwitch } from './ui'

/** Шапка и поле страницы после входа: логотип организатора, язык (FR-LANG-8) и выход. */
export function Shell({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const logout = useLogout()
  const prefs = useMutation({
    mutationFn: (lang: Lang) => unwrap(api.PUT('/me/preferences', { body: { lang } })),
    // Профиль в кеше тоже меняется: по нему выбирается язык тестирования по умолчанию.
    onSuccess: (_, lang) => qc.setQueryData<Me | null>(meKey, (me) => (me ? { ...me, preferred_lang: lang } : me)),
  })

  return (
    <div className="ui-page">
      <header className="ui-header">
        <Link href="/" className="ui-header__brand">
          <Logo />
          <span className="ui-header__title">{t('app.title')}</span>
        </Link>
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
      <main className="ui-main">{children}</main>
    </div>
  )
}
