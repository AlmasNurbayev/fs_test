import { useLogout } from '@shared/session'

import { ChangePasswordForm } from '../components/ChangePasswordForm'
import { useI18n } from '../i18n'
import { Button } from '../ui/Button'
import { StaffAuthFrame } from '../layout/StaffAuthFrame'

/** Обязательная смена пароля, заданного не самим пользователем (FR-AU-8). */
export function ChangePasswordPage() {
  const { t } = useI18n()
  const logout = useLogout()
  return (
    <StaffAuthFrame>
      <h1 className="fs-auth__title">{t('password.title')}</h1>
      <p>{t('password.forcedHint')}</p>
      <ChangePasswordForm />
      <p>
        <Button variant="quiet" onPress={() => logout.mutate()}>
          {t('nav.logout')}
        </Button>
      </p>
    </StaffAuthFrame>
  )
}
