import { Button, Card, Typography } from 'antd'

import { useLogout } from '@fs/shared/session'

import { ChangePasswordForm } from '../components/ChangePasswordForm'
import { useI18n } from '../i18n'

/** Обязательная смена пароля, заданного не самим пользователем (FR-AU-8). */
export function ChangePasswordPage() {
  const { t } = useI18n()
  const logout = useLogout()
  return (
    <div className="fs-center">
      <Card className="fs-auth-card">
        <Typography.Title level={3}>{t('password.title')}</Typography.Title>
        <Typography.Paragraph>{t('password.forcedHint')}</Typography.Paragraph>
        <ChangePasswordForm />
        <Button type="link" className="fs-auth-card__aside" onClick={() => logout.mutate()}>
          {t('nav.logout')}
        </Button>
      </Card>
    </div>
  )
}
