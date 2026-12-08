import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useLocation } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card } from '../../ui/Card'
import { Pagination } from '../../ui/Pagination'
import { StatusFilter, type TestStatusFilter } from './TestStatus'
import { TestTable } from './TestTable'

const PAGE_SIZE = 20

/** Тестирования всех доступных проектов, недавно изменённые сверху. */
export default function TestListPage() {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const [page, setPage] = useState(1)
  const [status, setStatus] = useState<TestStatusFilter | undefined>('current')
  const list = useQuery({
    queryKey: ['tests', 'list', { status, page }],
    queryFn: () =>
      unwrap(
        api.GET('/tests', { params: { query: { status, sort: '-updated_at', limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE } } }),
      ),
    placeholderData: keepPreviousData,
  })

  return (
    <Card
      title={t('tests.title')}
      extra={
        <Button variant="primary" onPress={() => navigate('/tests/new')}>
          {t('tests.create')}
        </Button>
      }
    >
      <div className="fs-filters">
        <StatusFilter
          value={status}
          onChange={(v) => {
            setStatus(v)
            setPage(1)
          }}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <TestTable items={list.data?.items ?? []} loading={list.isPending} busy={list.isFetching} withProject />
      <Pagination page={page} pageSize={PAGE_SIZE} total={list.data?.total ?? 0} onChange={setPage} />
    </Card>
  )
}
