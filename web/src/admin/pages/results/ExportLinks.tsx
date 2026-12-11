import { can } from '@shared/api'
import { FileIcon } from '@shared/FileIcon'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { exportHref, type ExportQuery } from './resultUtils'

/**
 * Кнопки выгрузки отчёта в PDF и XLSX (FR-RE-1) с теми же параметрами, что на экране; только
 * с правом «Выгрузка» (4.10.3). Файл отдаёт сервер, имя — из Content-Disposition. На кнопках —
 * значки форматов, подпись «Скачать PDF» — в доступном имени и всплывающей подсказке.
 */
export function ExportLinks({ path, query = {} }: { path: string; query?: ExportQuery }) {
  const { t } = useI18n()
  const me = useMe().data
  if (!can(me, 'reports.export')) return null
  return (
    <span className="fs-export">
      <a className="ui-button ui-button--secondary fs-file-button" href={exportHref(path, query, 'pdf')} download aria-label={t('export.pdf')} title={t('export.pdf')}>
        <FileIcon kind="pdf" />
      </a>
      <a className="ui-button ui-button--secondary fs-file-button" href={exportHref(path, query, 'xlsx')} download aria-label={t('export.xlsx')} title={t('export.xlsx')}>
        <FileIcon kind="xlsx" />
      </a>
    </span>
  )
}
