import type { ReactNode } from 'react'
import { Link, useLocation } from 'wouter'

import { can, canReadClients, canReadProjects, canReadSoftware, canReadTopics, type Me } from '@shared/api'
import { useLogout } from '@shared/session'

import { useI18n } from '../i18n'
import { Button } from '../ui/Button'

export function AppLayout({ me, children }: { me: Me; children: ReactNode }) {
  const { t } = useI18n()
  const [location] = useLocation()
  const logout = useLogout()

  const items = [
    { href: '/', label: t('nav.home') },
    canReadClients(me) && { href: '/clients', label: t('nav.clients') },
    canReadProjects(me) && { href: '/projects', label: t('nav.projects') },
    can(me, 'clients.manage') && { href: '/examinees', label: t('nav.examinees') },
    canReadTopics(me) && { href: '/topics', label: t('nav.topics') },
    can(me, 'questions.manage') && { href: '/questions', label: t('nav.questions') },
    can(me, 'tests.manage') && { href: '/tests', label: t('nav.tests') },
    can(me, 'assignments.manage') && { href: '/assignments', label: t('nav.assignments') },
    can(me, 'reports.personal') && { href: '/results', label: t('nav.results') },
    can(me, 'reports.certificate') && { href: '/certificates', label: t('nav.certificates') },
    canReadSoftware(me) && { href: '/software', label: t('nav.software') },
    can(me, 'users.manage') && { href: '/users', label: t('nav.users') },
    can(me, 'settings.manage') && { href: '/settings', label: t('nav.settings') },
    { href: '/profile', label: t('nav.profile') },
    can(me, 'api.spec') && { href: '/api-docs', label: t('nav.apiDocs') },
  ].filter((i) => !!i)
  const isCurrent = (href: string) => location === href || (href !== '/' && location.startsWith(href + '/'))

  return (
    <div className="fs-layout">
      <aside className="fs-sider">
        <div className="fs-brand">
          <div className="fs-brand__title">{t('app.title')}</div>
          <div className="fs-brand__subtitle">{t('app.subtitle')}</div>
        </div>
        <nav className="ui-nav" aria-label={t('nav.label')}>
          {items.map((i) => (
            <Link key={i.href} href={i.href} aria-current={isCurrent(i.href) ? 'page' : undefined}>
              {i.label}
            </Link>
          ))}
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
