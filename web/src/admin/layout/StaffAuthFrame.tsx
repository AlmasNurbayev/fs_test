import type { ReactNode } from 'react'

import { useI18n } from '../i18n'
import { Card } from '../ui/Card'

/**
 * Рамка входа в админку: тёмный фон и метка «Администрирование», чтобы вход сотрудника
 * не путался с входом тестируемого (светлая страница с переключателем РУС/ҚАЗ).
 */
export function StaffAuthFrame({ children, footer }: { children: ReactNode; footer?: ReactNode }) {
  const { t } = useI18n()
  return (
    <main className="fs-staff-auth">
      <div className="fs-staff-auth__panel">
        <div className="fs-staff-auth__brand">
          <span>{t('app.title')}</span>
          <span className="fs-staff-auth__badge">{t('app.subtitle')}</span>
        </div>
        <Card>{children}</Card>
        {footer && <div className="fs-staff-auth__footer">{footer}</div>}
      </div>
    </main>
  )
}
