import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { Link, useLocation } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { Pagination } from '../../ui/Pagination'
import { versionRange } from './questionForm'

/** Вопросы самой темы, без подтем (FR-Q-5). Фильтры и массовые действия — часть 2.2. */
export function TopicQuestions({ topicId, canCreate }: { topicId: number; canCreate: boolean }) {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const list = useQuery({
    queryKey: ['questions', 'list', topicId, page, pageSize],
    queryFn: () =>
      unwrap(api.GET('/questions', { params: { query: { topic_id: topicId, limit: pageSize, offset: (page - 1) * pageSize } } })),
    placeholderData: keepPreviousData,
  })

  return (
    <>
      {canCreate && (
        <div className="fs-filters">
          <Button variant="primary" onPress={() => navigate(`/questions/new?topic=${topicId}`)}>
            {t('question.create')}
          </Button>
        </div>
      )}
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      {list.isLoading ? (
        <Loading label={t('common.loading')} />
      ) : (
        <div className="ui-table-wrap">
          <Table aria-label={t('question.listTitle')} className="ui-table">
            <TableHeader>
              <Column id="text" isRowHeader>
                {t('question.text')}
              </Column>
              <Column id="type">{t('question.type')}</Column>
              <Column id="software">{t('question.software')}</Column>
              <Column id="weight">{t('question.weight')}</Column>
              <Column id="status">{t('question.status')}</Column>
            </TableHeader>
            <TableBody items={list.data?.items ?? []} renderEmptyState={() => <div className="ui-table__empty">{t('question.empty')}</div>}>
              {(q) => (
                <Row id={q.id}>
                  <Cell>
                    <Link href={`/questions/${q.id}`} className="ui-link fs-clamp">
                      {q.text}
                    </Link>
                  </Cell>
                  <Cell>{t(q.type === 'single' ? 'question.singleShort' : 'question.multiShort')}</Cell>
                  <Cell>{versionRange(q) ?? '—'}</Cell>
                  <Cell>{String(q.weight).replace('.', ',')}</Cell>
                  <Cell>
                    {q.is_active ? <Tag tone="success">{t('question.statusActive')}</Tag> : <Tag>{t('question.statusInactive')}</Tag>}
                    {q.first_used_at && <Tag tone="accent">{t('question.statusUsed')}</Tag>}
                  </Cell>
                </Row>
              )}
            </TableBody>
          </Table>
        </div>
      )}
      <Pagination
        page={page}
        pageSize={pageSize}
        total={list.data?.total ?? 0}
        onChange={setPage}
        onPageSizeChange={(n) => {
          setPageSize(n)
          setPage(1)
        }}
      />
    </>
  )
}
