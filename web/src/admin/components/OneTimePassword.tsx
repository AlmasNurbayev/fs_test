import { useI18n } from '../i18n'
import { Alert } from '../ui/Card'
import { CopyButton } from '../ui/CopyButton'

/** Сгенерированный пароль — показывается один раз (FR-AU-8). */
export function OneTimePassword({ password, hint }: { password: string; hint?: string }) {
  const { t } = useI18n()
  return (
    <Alert tone="warning" title={t('user.oneTimePassword')}>
      <p className="fs-one-time-password">
        <code>{password}</code> <CopyButton text={password} />
      </p>
      <p className="ui-muted">{hint ?? t('user.oneTimePasswordHint')}</p>
    </Alert>
  )
}
