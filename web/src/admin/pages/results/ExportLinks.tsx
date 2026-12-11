import { useState } from 'react'

import { can } from '@shared/api'
import { FileIcon } from '@shared/FileIcon'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { CheckboxInput } from '../../ui/inputs'
import { exportHref, type ExportQuery } from './resultUtils'

/**
 * Кнопки выгрузки отчёта в PDF и XLSX (FR-RE-1) с теми же параметрами, что на экране; только
 * с правом «Выгрузка» (4.10.3). Файл отдаёт сервер, имя — из Content-Disposition. На кнопках —
 * значки форматов, подпись «Скачать PDF» — в доступном имени и всплывающей подсказке.
 *
 * answers — в отчёте могут быть правильные ответы: по умолчанию файл без них, отметка
 * «С правильными ответами» — только с правом на них; такой файл сервер помечает «не пересылать»
 * (решение 125).
 *
 * caption — подпись группы, когда рядом есть другие выгрузки (протокол): кнопки и флажок
 * обводятся рамкой, чтобы было видно, к чему относится «С правильными ответами».
 */
export function ExportLinks({ path, query = {}, answers = false, caption }: { path: string; query?: ExportQuery; answers?: boolean; caption?: string }) {
  const { t } = useI18n()
  const me = useMe().data
  const [withAnswers, setWithAnswers] = useState(false)
  if (!can(me, 'reports.export')) return null
  const offer = answers && can(me, 'reports.correct_answers')
  const q = offer && withAnswers ? { ...query, answers: 'true' } : query
  const suffix = offer && withAnswers ? ` ${t('export.withAnswers')}` : ''
  const Box = caption ? 'fieldset' : 'span'
  return (
    <Box className={caption ? 'fs-export fs-export--boxed' : 'fs-export'} aria-label={caption}>
      {caption && <span className="fs-export__caption" aria-hidden="true">{caption}</span>}
      {offer && <CheckboxInput label={t('export.answers')} value={withAnswers} onChange={setWithAnswers} />}
      <a className="ui-button ui-button--secondary fs-file-button" href={exportHref(path, q, 'pdf')} download aria-label={t('export.pdf') + suffix} title={t('export.pdf') + suffix}>
        <FileIcon kind="pdf" />
      </a>
      <a className="ui-button ui-button--secondary fs-file-button" href={exportHref(path, q, 'xlsx')} download aria-label={t('export.xlsx') + suffix} title={t('export.xlsx') + suffix}>
        <FileIcon kind="xlsx" />
      </a>
    </Box>
  )
}
