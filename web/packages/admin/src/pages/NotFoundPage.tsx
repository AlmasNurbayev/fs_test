import { Button, Result } from 'antd'
import { Link } from 'wouter'

import { useI18n } from '../i18n'

export function NotFoundPage() {
  const { t } = useI18n()
  return (
    <Result
      status="404"
      title={t('notFound.title')}
      extra={
        <Link href="/" asChild>
          <Button type="primary">{t('notFound.home')}</Button>
        </Link>
      }
    />
  )
}
