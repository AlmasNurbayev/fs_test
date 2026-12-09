import { useQuery } from '@tanstack/react-query'
import { Link } from 'wouter'

import { api, unwrap } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Alert } from '../../ui/Card'

/**
 * История вопроса: кто и когда создавал, менял, включал и отключал (FR-AUD-1). Тексты в журнал
 * не пишутся, поэтому показываются названия изменённых полей. `version` — updated_at вопроса:
 * после сохранения он меняется, и история обновляется.
 */
export function QuestionHistory({ id, version }: { id: number; version: string }) {
  const { t, tryT } = useI18n()
  const history = useQuery({
    queryKey: ['questions', id, 'history', version],
    queryFn: () => unwrap(api.GET('/questions/{questionId}/history', { params: { path: { questionId: id } } })),
  })

  return (
    <div className="fs-section">
      <h3>{t('question.history')}</h3>
      <p className="ui-muted">{t('question.historyHint')}</p>
      {history.isLoading && <Loading label={t('common.loading')} />}
      {history.isError && <Alert tone="error" title={errorText(history.error, tryT)} />}
      {history.data && history.data.items.length === 0 && <p className="ui-muted">{t('question.historyEmpty')}</p>}
      {history.data && history.data.items.length > 0 && (
        <div className="ui-table-wrap">
          <table className="ui-table">
            <thead>
              <tr>
                <th>{t('question.history.at')}</th>
                <th>{t('question.history.who')}</th>
                <th>{t('question.history.what')}</th>
              </tr>
            </thead>
            <tbody>
              {history.data.items.map((item) => {
                const fields = item.changed.map((f) => t(`question.history.field.${f}`)).join(', ')
                return (
                  <tr key={item.id}>
                    <td>{formatDateTime(item.at)}</td>
                    <td>{item.user_name ?? t('question.history.system')}</td>
                    <td>
                      {t(`question.history.${item.action}`, { fields })}
                      {item.import_id !== null && <> · {t('question.history.viaImport', { id: item.import_id })}</>}
                      {item.source_question_id !== null && (
                        <>
                          {' · '}
                          <Link href={`/questions/${item.source_question_id}`} className="ui-link">
                            {t('question.history.fromQuestion', { id: item.source_question_id })}
                          </Link>
                        </>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
