import { can } from '@shared/api'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { exportHref, type ExportQuery } from './resultUtils'

/**
 * Кнопки выгрузки отчёта в PDF и XLSX (FR-RE-1) с теми же параметрами, что на экране; только
 * с правом «Выгрузка» (4.10.3). Файл отдаёт сервер, имя — из Content-Disposition.
 */
export function ExportLinks({ path, query = {} }: { path: string; query?: ExportQuery }) {
  const { t } = useI18n()
  const me = useMe().data
  if (!can(me, 'reports.export')) return null
  return (
    <span className="fs-export">
      <a className="ui-button ui-button--secondary" href={exportHref(path, query, 'pdf')} download>
        {t('export.pdf')}
      </a>
      <a className="ui-button ui-button--secondary" href={exportHref(path, query, 'xlsx')} download>
        {t('export.xlsx')}
      </a>
    </span>
  )
}
