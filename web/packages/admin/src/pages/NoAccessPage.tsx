import { Button, Result } from 'antd'

import { useLogout } from '@fs/shared/session'

import { useI18n } from '../i18n'

/** Вошёл не сотрудник (тестируемый): админка ему не нужна. */
export function NoAccessPage() {
  const { t } = useI18n()
  const logout = useLogout()
  return (
    <Result
      status="403"
      title={t('noAccess.title')}
      subTitle={t('noAccess.text')}
      extra={[
        <Button key="examinee" type="primary" href="/">
          {t('noAccess.examinee')}
        </Button>,
        <Button key="logout" onClick={() => logout.mutate()}>
          {t('nav.logout')}
        </Button>,
      ]}
    />
  )
}
