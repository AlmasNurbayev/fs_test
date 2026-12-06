import { Alert, Typography } from 'antd'

import { useI18n } from '../i18n'

/** Сгенерированный пароль — показывается один раз (FR-AU-8). */
export function OneTimePassword({ password }: { password: string }) {
  const { t } = useI18n()
  return (
    <Alert
      type="warning"
      showIcon
      title={t('user.oneTimePassword')}
      description={
        <>
          <Typography.Paragraph copyable={{ text: password, tooltips: [t('common.copy'), t('common.copied')] }} className="fs-one-time-password">
            <code>{password}</code>
          </Typography.Paragraph>
          <Typography.Text type="secondary">{t('user.oneTimePasswordHint')}</Typography.Text>
        </>
      }
    />
  )
}
