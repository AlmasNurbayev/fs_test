import { ApiOutlined, HomeOutlined, LogoutOutlined, TeamOutlined, UserOutlined } from '@ant-design/icons'
import { Button, Layout, Menu, Typography } from 'antd'
import type { ReactNode } from 'react'
import { Link, useLocation } from 'wouter'

import { can, type Me } from '@fs/shared/api'
import { useLogout } from '@fs/shared/session'

import { useI18n } from '../i18n'

export function AppLayout({ me, children }: { me: Me; children: ReactNode }) {
  const { t } = useI18n()
  const [location] = useLocation()
  const logout = useLogout()

  const items = [
    { key: '/', icon: <HomeOutlined />, label: <Link href="/">{t('nav.home')}</Link> },
    can(me, 'users.manage') && { key: '/users', icon: <TeamOutlined />, label: <Link href="/users">{t('nav.users')}</Link> },
    { key: '/profile', icon: <UserOutlined />, label: <Link href="/profile">{t('nav.profile')}</Link> },
    can(me, 'api.spec') && { key: '/api-docs', icon: <ApiOutlined />, label: <Link href="/api-docs">{t('nav.apiDocs')}</Link> },
  ].filter((i) => !!i)
  const selected = items.map((i) => i.key).filter((k) => k === location || (k !== '/' && location.startsWith(k + '/')))

  return (
    <Layout className="fs-layout">
      <Layout.Sider breakpoint="lg" collapsedWidth={0} theme="light" width={232}>
        <div className="fs-brand">
          <div className="fs-brand__title">{t('app.title')}</div>
          <div className="fs-brand__subtitle">{t('app.subtitle')}</div>
        </div>
        <Menu mode="inline" selectedKeys={selected} items={items} />
      </Layout.Sider>
      <Layout>
        <Layout.Header className="fs-header">
          <Typography.Text>{me.full_name}</Typography.Text>
          <Button icon={<LogoutOutlined />} onClick={() => logout.mutate()} loading={logout.isPending}>
            {t('nav.logout')}
          </Button>
        </Layout.Header>
        <Layout.Content className="fs-content">{children}</Layout.Content>
      </Layout>
    </Layout>
  )
}
