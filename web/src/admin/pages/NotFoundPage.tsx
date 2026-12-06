import { Link } from 'wouter'

import { useI18n } from '../i18n'
import { Result } from '../ui/Card'

export function NotFoundPage() {
  const { t } = useI18n()
  return (
    <Result
      title={t('notFound.title')}
      actions={
        <Link href="/" className="ui-button ui-button--primary ui-button--md">
          {t('notFound.home')}
        </Link>
      }
    />
  )
}
