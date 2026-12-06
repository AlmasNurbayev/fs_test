import { Card, Typography } from 'antd'

import type { Me } from '@fs/shared/api'

import { useI18n } from '../i18n'

export function HomePage({ me }: { me: Me }) {
  const { t, tryT } = useI18n()
  const roles = me.roles.map((r) => tryT(`role.${r}`) ?? r).join(', ')
  return (
    <Card>
      <Typography.Title level={3}>{t('home.welcome', { name: me.full_name })}</Typography.Title>
      <Typography.Paragraph>{t('home.roles', { roles })}</Typography.Paragraph>
      <Typography.Paragraph type="secondary">{t('home.stage')}</Typography.Paragraph>
    </Card>
  )
}
