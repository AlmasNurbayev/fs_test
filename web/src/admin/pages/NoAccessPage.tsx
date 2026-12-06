import { useLogout } from '@shared/session'

import { useI18n } from '../i18n'
import { Button } from '../ui/Button'
import { Result } from '../ui/Card'

/** Вошёл не сотрудник (тестируемый): админка ему не нужна. */
export function NoAccessPage() {
  const { t } = useI18n()
  const logout = useLogout()
  return (
    <main>
      <Result
        title={t('noAccess.title')}
        text={t('noAccess.text')}
        actions={
          <>
            <a className="ui-button ui-button--primary ui-button--md" href="/">
              {t('noAccess.examinee')}
            </a>
            <Button onPress={() => logout.mutate()}>{t('nav.logout')}</Button>
          </>
        }
      />
    </main>
  )
}
