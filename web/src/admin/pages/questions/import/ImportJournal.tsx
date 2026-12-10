import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'wouter'

import { api, unwrap } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../../i18n'
import { Alert, Tag } from '../../../ui/Card'
import { Pagination } from '../../../ui/Pagination'
import { formatSize } from './importUtils'

const STATUS_TONE = { preview: 'warning', committed: 'success', cancelled: undefined, failed: 'error' } as const

/** Журнал импортов (FR-IMP-7): администратор видит все, остальные — свои. */
export function ImportJournal() {
  const { t, tryT } = useI18n()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const list = useQuery({
    queryKey: ['imports', 'list', page, pageSize],
    queryFn: () => unwrap(api.GET('/imports', { params: { query: { limit: pageSize, offset: (page - 1) * pageSize } } })),
    placeholderData: keepPreviousData,
  })

  if (list.isError) return <Alert tone="error" title={errorText(list.error, tryT)} />
  const items = list.data?.items ?? []
  return (
    <>
      <div className="ui-table-wrap">
        <table className="ui-table">
          <caption className="visually-hidden">{t('import.journal')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('import.col.date')}</th>
              <th scope="col">{t('import.col.who')}</th>
              <th scope="col">{t('import.file')}</th>
              <th scope="col">{t('import.col.target')}</th>
              <th scope="col">{t('import.col.status')}</th>
              <th scope="col">{t('import.col.result')}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((i) => (
              <tr key={i.id}>
                <td>{formatDateTime(i.created_at)}</td>
                <td>{i.uploaded_by_name}</td>
                <td>
                  {i.status === 'preview' ? (
                    <Link href={`/questions/import?import=${i.id}`} className="ui-link">
                      {i.file_name}
                    </Link>
                  ) : (
                    i.file_name
                  )}
                  <div className="ui-muted">{formatSize(i.file_size)}</div>
                </td>
                <td>
                  {i.topic_name === null ? (
                    <span className="ui-muted">{t('import.modeName.update')}</span>
                  ) : (
                    <>
                      {i.topic_name}
                      <div className="ui-muted">{i.owner_name ?? t('topics.library')}</div>
                    </>
                  )}
                </td>
                <td>
                  <Tag tone={STATUS_TONE[i.status]}>{t(`import.status.${i.status}`)}</Tag>
                </td>
                <td>
                  {i.status === 'committed' ? t('import.resultCounts', { created: i.created_count, updated: i.updated_count, skipped: i.skipped_count }) : '—'}
                </td>
              </tr>
            ))}
            {items.length === 0 && (
              <tr>
                <td colSpan={6} className="ui-table__empty">
                  {list.isPending ? t('common.loading') : t('import.journalEmpty')}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <Pagination page={page} pageSize={pageSize} total={list.data?.total ?? 0} onChange={setPage} onPageSizeChange={(n) => { setPageSize(n); setPage(1) }} />
    </>
  )
}
