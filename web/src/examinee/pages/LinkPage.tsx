import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useSyncExternalStore } from 'react'
import { Link, useLocation } from 'wouter'

import { api, ApiError, unwrap } from '@shared/api'
import { formatInZone } from '@shared/format'
import { errorText } from '@shared/i18n/errors'
import { meKey } from '@shared/session'

import { Logo } from '../components/Logo'
import { Button, Card, ErrorBox, LangSwitch } from '../components/ui'
import { saveLang, useI18n } from '../i18n'

const subscribeHash = (notify: () => void) => {
  window.addEventListener('hashchange', notify)
  return () => window.removeEventListener('hashchange', notify)
}

/**
 * Вход по одноразовой ссылке `/link#токен` (FR-AS-4). Токен — во фрагменте и уходит на
 * сервер только в теле запроса; после входа он исчезает из адреса и истории браузера.
 * Запрос, а не мутация: повторный вызов эффекта не открывает вторую сессию.
 */
export function LinkPage() {
  const { t, tryT, lang } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const token = useSyncExternalStore(subscribeHash, () => window.location.hash.slice(1))
  const enter = useQuery({
    queryKey: ['link', token],
    queryFn: () => unwrap(api.POST('/auth/link', { body: { token } })),
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
  })

  const me = enter.data
  useEffect(() => {
    if (!me) return
    void (async () => {
      // Незаконченный запрос профиля не должен затереть вход, а данные прежнего
      // пользователя этого браузера — остаться в кеше.
      await qc.cancelQueries({ queryKey: meKey })
      qc.removeQueries({ queryKey: ['my'] })
      qc.setQueryData(meKey, me)
      navigate('/', { replace: true })
    })()
  }, [me, qc, navigate])

  return (
    <main className="ui-page ui-page--center">
      <Card narrow>
        <Logo size="lg" />
        <div className="ui-card__head">
          <h1>{t('app.title')}</h1>
          <LangSwitch onChange={saveLang} />
        </div>
        {enter.isError ? (
          <>
            <ErrorBox>
              {errorText(enter.error, tryT)}
              {opens(enter.error, lang, (vars) => ` ${t('link.opens', vars)}`)}
            </ErrorBox>
            <Button variant="secondary" onClick={() => void enter.refetch()} loading={enter.isFetching}>
              {t('link.retry')}
            </Button>{' '}
            <Link href="/" className="ui-link">
              {t('link.home')}
            </Link>
          </>
        ) : (
          <p className="ui-muted">{t('link.entering')}</p>
        )}
      </Card>
    </main>
  )
}

/** Когда откроется — из details ошибки link_not_started. */
function opens(err: unknown, lang: 'ru' | 'kk', text: (vars: { date: string; zone: string }) => string): string {
  if (!(err instanceof ApiError) || err.code !== 'link_not_started') return ''
  const d = err.details as { starts_at?: string; time_zone?: string } | undefined
  return d?.starts_at && d.time_zone ? text({ date: formatInZone(d.starts_at, d.time_zone, lang), zone: d.time_zone }) : ''
}
