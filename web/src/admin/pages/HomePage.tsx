import type { Me } from '@shared/api'

import { useI18n } from '../i18n'
import { Card } from '../ui/Card'

export function HomePage({ me }: { me: Me }) {
  const { t, tryT } = useI18n()
  const roles = me.roles.map((r) => tryT(`role.${r}`) ?? r).join(', ')
  return (
    <Card title={t('home.welcome', { name: me.full_name })}>
      <p>{t('home.roles', { roles })}</p>
      <p className="ui-muted">{t('home.stage')}</p>
    </Card>
  )
}
