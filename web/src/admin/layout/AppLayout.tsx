import { useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Link, useLocation } from 'wouter'

import { can, canReadClients, canReadProjects, canReadSoftware, canReadTopics, type Me, type Schemas } from '@shared/api'
import { useLogout } from '@shared/session'

import { useI18n } from '../i18n'
import { Button } from '../ui/Button'

export function AppLayout({ me, children }: { me: Me; children: ReactNode }) {
  const { t } = useI18n()
  const [location] = useLocation()
  const logout = useLogout()

  type Item = { href: string; label: string }
  const pick = (list: (Item | false)[]) => list.filter((i): i is Item => !!i)
  // Разделы сгруппированы; группа видна, если в ней есть хоть один доступный раздел.
  const groups = [
    {
      id: 'customers',
      title: t('nav.groupCustomers'),
      items: pick([
        canReadClients(me) && { href: '/clients', label: t('nav.clients') },
        can(me, 'clients.manage') && { href: '/examinees', label: t('nav.examinees') },
        canReadProjects(me) && { href: '/projects', label: t('nav.projects') },
      ]),
    },
    {
      id: 'bank',
      title: t('nav.groupBank'),
      items: pick([
        canReadTopics(me) && { href: '/topics', label: t('nav.topics') },
        can(me, 'questions.manage') && { href: '/questions', label: t('nav.questions') },
        can(me, 'questions.manage') && { href: '/questions/import', label: t('nav.import') },
        canReadSoftware(me) && { href: '/software', label: t('nav.software') },
      ]),
    },
    {
      id: 'tests',
      title: t('nav.groupTests'),
      items: pick([
        can(me, 'tests.manage') && { href: '/tests', label: t('nav.tests') },
        can(me, 'assignments.manage') && { href: '/assignments', label: t('nav.assignments') },
        can(me, 'reports.personal') && { href: '/results', label: t('nav.results') },
        can(me, 'reports.certificate') && { href: '/certificates', label: t('nav.certificates') },
      ]),
    },
    {
      id: 'admin',
      title: t('nav.groupAdmin'),
      items: pick([
        can(me, 'users.manage') && { href: '/users', label: t('nav.users') },
        can(me, 'settings.manage') && { href: '/settings', label: t('nav.settings') },
        can(me, 'api.spec') && { href: '/api-docs', label: t('nav.apiDocs') },
      ]),
    },
  ].filter((g) => g.items.length > 0)
  const all = [{ href: '/' }, { href: '/profile' }, ...groups.flatMap((g) => g.items)]
  // Текущий — самый длинный подходящий адрес: «Импорт» (/questions/import) не подсвечивает «Вопросы».
  const current = all
    .filter((i) => location === i.href || (i.href !== '/' && location.startsWith(i.href + '/')))
    .sort((a, b) => b.href.length - a.href.length)[0]?.href
  const link = (i: Item) => (
    <Link key={i.href} href={i.href} aria-current={i.href === current ? 'page' : undefined}>
      {i.label}
    </Link>
  )

  return (
    <div className="fs-layout">
      <aside className="fs-sider">
        <div className="fs-brand">
          <BrandLogo />
          <div>
            <div className="fs-brand__title">{t('app.title')}</div>
            <div className="fs-brand__subtitle">{t('app.subtitle')}</div>
          </div>
        </div>
        <nav className="ui-nav" aria-label={t('nav.label')}>
          {link({ href: '/', label: t('nav.home') })}
          {groups.map((g) => (
            <section key={g.id} className="ui-nav__group" aria-labelledby={`nav-${g.id}`}>
              <h2 id={`nav-${g.id}`} className="ui-nav__title">
                {g.title}
              </h2>
              {g.items.map(link)}
            </section>
          ))}
          <div className="ui-nav__group">{link({ href: '/profile', label: t('nav.profile') })}</div>
        </nav>
      </aside>
      <div className="fs-main">
        <header className="fs-header">
          <span>{me.full_name}</span>
          <Button onPress={() => logout.mutate()} loading={logout.isPending}>
            {t('nav.logout')}
          </Button>
        </header>
        <main className="fs-content">{children}</main>
      </div>
    </div>
  )
}

/**
 * Логотип организатора из «Настроек» (FR-RE-7): тот же, что в PDF. Нет логотипа — сервер отвечает
 * 404, и картинка просто не показывается. Пока администратор в «Настройках», их данные уже в кеше:
 * после замены или удаления логотипа шапка обновляется сразу, без перезагрузки.
 */
function BrandLogo() {
  const organizer = useQuery<Schemas['Organizer']>({ queryKey: ['settings', 'organizer'], enabled: false })
  const [failed, setFailed] = useState<string | null>(null)
  const logo = organizer.data?.logo
  if (organizer.data && !logo) return null
  const src = `/api/v1/settings/organizer/logo${logo ? `?v=${logo.id}` : ''}`
  if (failed === src) return null
  return <img className="fs-brand__logo" src={src} alt="" onError={() => setFailed(src)} />
}
