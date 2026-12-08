import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useLocation } from 'wouter'

import { api, unwrap, type Project } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { Pagination } from '../../ui/Pagination'
import { StatusFilter, type TestStatusFilter } from './TestStatus'
import { TestTable } from './TestTable'

const PAGE_SIZE = 20

/** Тестирования проекта. Новое — только в действующем проекте (решение 78). */
export function ProjectTests({ project }: { project: Project }) {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const [page, setPage] = useState(1)
  const [status, setStatus] = useState<TestStatusFilter | undefined>('current')
  const list = useQuery({
    queryKey: ['tests', 'list', { project: project.id, status, page }],
    queryFn: () =>
      unwrap(
        api.GET('/tests', {
          params: { query: { project_id: project.id, status, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE } },
        }),
      ),
    placeholderData: keepPreviousData,
  })

  return (
    <>
      <div className="fs-filters">
        <StatusFilter
          value={status}
          onChange={(v) => {
            setStatus(v)
            setPage(1)
          }}
        />
        {project.is_active && (
          <div className="fs-filters__end">
            <Button variant="primary" onPress={() => navigate(`/tests/new?project=${project.id}`)}>
              {t('tests.create')}
            </Button>
          </div>
        )}
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <TestTable items={list.data?.items ?? []} loading={list.isPending} busy={list.isFetching} />
      <Pagination page={page} pageSize={PAGE_SIZE} total={list.data?.total ?? 0} onChange={setPage} />
      {!project.is_active && <p className="ui-muted">{t('tests.projectArchived')}</p>}
    </>
  )
}
