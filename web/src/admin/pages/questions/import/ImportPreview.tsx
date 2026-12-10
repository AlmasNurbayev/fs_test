import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Checkbox } from 'react-aria-components'
import { Link } from 'wouter'

import { api, isApiError, unwrap } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'

import { useI18n } from '../../../i18n'
import { Button } from '../../../ui/Button'
import { Alert, Tag } from '../../../ui/Card'
import { SwitchInput } from '../../../ui/inputs'
import { ConfirmButton } from '../../../ui/overlays'
import { Pagination } from '../../../ui/Pagination'
import { toast } from '../../../ui/toast'
import { canCommit, cleanLines, countRows, excludedLines, type ImportPreview, type ImportProblem, rowHasErrors, rowIdle } from './importUtils'
import { SelectionToolbar } from './SelectionToolbar'

/** Текст проблемы строки: свои тексты импорта, затем общие тексты полей вопроса. */
function useProblemText() {
  const { tryT } = useI18n()
  return (p: ImportProblem) => {
    const text = tryT(`import.problem.${p.code}`) ?? fieldText(p.code, tryT, { px: 4000 })
    return `${p.column}: ${text}${p.value ? ` («${p.value}»)` : ''}`
  }
}

function Problems({ problems }: { problems: ImportProblem[] }) {
  const text = useProblemText()
  if (problems.length === 0) return <span className="ui-muted">—</span>
  return (
    <ul className="fs-import-problems">
      {problems.map((p, i) => (
        <li key={i} className={p.warning ? 'fs-import-problems__warning' : 'fs-import-problems__error'}>
          {text(p)}
        </li>
      ))}
    </ul>
  )
}

/**
 * Шаг 2 импорта (FR-IMP-3): параметры, итог, таблица строк с проблемами. Строки можно
 * исключить; пока в неисключённых есть ошибки, «Загрузить» недоступна. Сохраняет сервер
 * одной транзакцией (FR-IMP-6).
 */
export function ImportPreviewView({ preview, onDone }: { preview: ImportPreview; onDone: (committed: boolean) => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  // Отмечены строки, которые загрузятся; по умолчанию — все без ошибок.
  const [included, setIncluded] = useState<ReadonlySet<number>>(() => new Set(cleanLines(preview.rows)))
  const [onlyProblems, setOnlyProblems] = useState(false)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)

  const counts = countRows(preview.rows, included)
  const errorRows = preview.rows.filter(rowHasErrors).length
  const visible = preview.rows.filter((r) => !onlyProblems || r.problems.length > 0)
  const shown = visible.slice((page - 1) * pageSize, page * pageSize)
  const fileErrors = preview.file_problems.filter((p) => !p.warning)

  const refresh = () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ['imports'] }),
      qc.invalidateQueries({ queryKey: ['questions'] }),
      qc.invalidateQueries({ queryKey: ['topics'] }),
    ])

  const commit = useMutation({
    mutationFn: () =>
      unwrap(api.POST('/imports/{importId}/commit', { params: { path: { importId: preview.id } }, body: { excluded_rows: excludedLines(preview.rows, included) } })),
    onSuccess: async (done) => {
      await refresh()
      toast.success(t('import.done', { created: done.created_count, updated: done.updated_count, skipped: done.skipped_count }))
      onDone(true)
    },
    // Файл или справочники изменились с предпросмотра — загрузим его заново.
    onError: async (err) => {
      if (isApiError(err, 'import_has_errors') || isApiError(err, 'import_row_failed')) {
        await qc.invalidateQueries({ queryKey: ['imports', preview.id] })
      }
    },
  })
  const cancel = useMutation({
    mutationFn: () => unwrap(api.DELETE('/imports/{importId}', { params: { path: { importId: preview.id } } })),
    onSuccess: async () => {
      await refresh()
      onDone(false)
    },
  })

  const toggle = (line: number, on: boolean) => {
    const next = new Set(included)
    if (on) next.add(line)
    else next.delete(line)
    setIncluded(next)
  }

  return (
    <div className="fs-import-preview">
      <dl className="fs-import-params">
        <dt>{t('import.mode')}</dt>
        <dd>{t(`import.modeName.${preview.mode}`)}</dd>
        {/* У обновления по ID нет владельца, темы и ПО: они остаются как у вопросов (решение 113). */}
        {preview.mode === 'add' && (
          <>
            <dt>{t('import.owner')}</dt>
            <dd>{preview.owner_name ?? t('topics.library')}</dd>
            <dt>{t('import.topic')}</dt>
            <dd>{preview.topic_name}</dd>
            <dt>{t('question.software')}</dt>
            <dd>{preview.software_name ?? t('question.noSoftware')}</dd>
          </>
        )}
        <dt>{t('import.file')}</dt>
        <dd>{preview.file_name}</dd>
      </dl>

      {fileErrors.length > 0 && (
        <Alert tone="error" title={t('import.fileProblems')}>
          <Problems problems={fileErrors} />
        </Alert>
      )}
      {preview.file_problems.some((p) => p.warning) && (
        <Alert tone="warning" title={t('import.fileWarnings')}>
          <Problems problems={preview.file_problems.filter((p) => p.warning)} />
        </Alert>
      )}

      {preview.mode !== 'add' && counts.update > 0 && (
        <Alert tone="warning" title={t('import.updateConfirm', { n: counts.update })}>
          {t('import.updateConfirmHint')}
        </Alert>
      )}

      <p className="fs-import-summary" aria-live="polite">
        {t('import.summary', { create: counts.create, update: counts.update, skip: counts.skip })}
        {counts.unchanged > 0 && <> {t('import.summaryUnchanged', { n: counts.unchanged })}</>}
        {errorRows > 0 && <Tag tone="error">{t('import.errorsLeft', { n: errorRows })}</Tag>}
      </p>

      <div className="fs-import-toolbar">
        <SwitchInput label={t('import.onlyProblems')} value={onlyProblems} onChange={(v) => { setOnlyProblems(v); setPage(1) }} />
        <SelectionToolbar onAll={() => setIncluded(new Set(cleanLines(preview.rows)))} onNone={() => setIncluded(new Set())} />
      </div>

      <div className="ui-table-wrap">
        <table className="ui-table">
          <caption className="visually-hidden">{t('import.rowsCaption')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('import.col.include')}</th>
              <th scope="col">{t('import.col.line')}</th>
              <th scope="col">{t('import.col.action')}</th>
              <th scope="col">{t('import.col.text')}</th>
              <th scope="col">{t('import.col.problems')}</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((r) => {
              const on = included.has(r.line)
              return (
                <tr key={r.line} className={on ? undefined : 'fs-import-row--excluded'}>
                  <td>
                    <Checkbox
                      className="ui-checkbox"
                      aria-label={t('import.includeRow', { n: r.line })}
                      isSelected={on}
                      isDisabled={rowIdle(r) || rowHasErrors(r)}
                      onChange={(v) => toggle(r.line, v)}
                    >
                      <span className="ui-checkbox__box" aria-hidden="true" />
                    </Checkbox>
                  </td>
                  <td>{r.line}</td>
                  <td>
                    {rowHasErrors(r) ? (
                      <Tag tone="error">{t('import.action.error')}</Tag>
                    ) : !on && !rowIdle(r) ? (
                      <Tag>{t('import.action.excluded')}</Tag>
                    ) : (
                      <Tag tone={r.action === 'create' ? 'success' : r.action === 'update' ? 'accent' : undefined}>{t(`import.action.${r.action}`)}</Tag>
                    )}
                    {r.question_id !== null && <div className="ui-muted">ID {r.question_id}</div>}
                  </td>
                  <td className="fs-clamp">{r.text || '—'}</td>
                  <td>
                    <Problems problems={r.problems} />
                  </td>
                </tr>
              )
            })}
            {shown.length === 0 && (
              <tr>
                <td colSpan={5} className="ui-table__empty">
                  {t('import.noRows')}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <Pagination page={page} pageSize={pageSize} total={visible.length} onChange={setPage} onPageSizeChange={(n) => { setPageSize(n); setPage(1) }} />

      {commit.isError && <Alert tone="error" title={errorText(commit.error, tryT)} />}
      {cancel.isError && <Alert tone="error" title={errorText(cancel.error, tryT)} />}

      <div className="fs-import-actions">
        <Button variant="primary" isDisabled={!canCommit(counts) || fileErrors.length > 0} loading={commit.isPending} onPress={() => commit.mutate()}>
          {t('import.commit', { n: counts.create + counts.update })}
        </Button>
        <ConfirmButton question={t('import.cancelQuestion')} onConfirm={() => cancel.mutate()} loading={cancel.isPending} variant="secondary">
          {t('import.cancel')}
        </ConfirmButton>
        <Link href="/questions" className="ui-link">
          {t('import.toQuestions')}
        </Link>
        <span className="ui-muted">{t('import.uploadedAt', { at: formatDateTime(preview.created_at) })}</span>
      </div>
    </div>
  )
}
