import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link as AriaLink, Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { Link, useLocation, useSearch } from 'wouter'

import { api, can, unwrap, type Schemas } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { ASSIGNMENT_STATUSES, statusTone } from '../assignments/assignmentUtils'
import { ExportLinks } from './ExportLinks'
import { OpenAttempt } from './OpenAttempt'
import { idParam, periodQuery, readParams, rowsQuery, writeParams, type ReportParams } from './reportParams'
import { certificateHref, formatScore } from './resultUtils'
import { PeriodInputs, StatsTable } from './StatsTable'

type Brief = NonNullable<Schemas['AttemptBrief']>
type AssignmentStatus = Schemas['AssignmentStatus']
type SortField = 'full_name' | 'department' | 'best' | 'last' | 'status'

const PARAMS = ['from', 'to', 'group', 'department', 'test', 'status', 'q', 'sort'] as const

/**
 * Отчёт по проекту (FR-RJ-1, FR-RJ-2): сводка по тестированиям за период и таблица тестируемых
 * с последним и лучшим результатом. Период — по дате назначения (решение 116); параметры — в адресе.
 */
export default function ProjectReportPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [, navigate] = useLocation()
  const params = readParams(useSearch(), PARAMS)
  const apply = (change: Partial<ReportParams>) => navigate(writeParams(`/reports/projects/${id}`, { ...params, ...change }), { replace: true })
  const common = { ...periodQuery(params), training_group: params.group || undefined, department: params.department || undefined }
  const summary = useQuery({
    queryKey: ['reports', 'project', id, common],
    queryFn: () => unwrap(api.GET('/reports/projects/{projectId}', { params: { path: { projectId: id }, query: common } })),
    placeholderData: keepPreviousData,
  })
  if (summary.isLoading) return <Loading label={t('common.loading')} />
  if (!summary.data) return <Result title={errorText(summary.error, tryT)} />
  const { project, tests, total } = summary.data
  return (
    <>
      <Card
        title={t('report.projectTitle', { name: project.name })}
        extra={
          <span className="fs-export">
            <ExportLinks path={`/reports/projects/${id}`} query={{ ...common, ...rowsQuery(params) }} />
            <Link href={`/projects/${project.id}`} className="ui-link">
              {t('report.toProject')}
            </Link>
          </span>
        }
      >
        <p className="ui-muted">
          {t('report.client')}:{' '}
          <Link href={`/clients/${project.client_id}`} className="ui-link">
            {project.client_name}
          </Link>
        </p>
        <div className="fs-filters">
          <PeriodInputs from={params.from ?? ''} to={params.to ?? ''} onChange={apply} />
          <SearchInput label={t('assign.group')} defaultValue={params.group ?? ''} onSubmit={(group) => apply({ group })} />
          <SearchInput label={t('report.department')} defaultValue={params.department ?? ''} onSubmit={(department) => apply({ department })} />
        </div>
        {summary.isError && <Alert tone="error" title={errorText(summary.error, tryT)} />}
        <StatsTable
          tests={tests}
          total={total}
          testHref={(s) =>
            // Карточка тестирования с вкладкой результатов; без доступа к ней — отбор в таблице ниже.
            can(me, 'tests.manage') ? `/tests/${s.test_id}?tab=results` : writeParams(`/reports/projects/${id}`, { ...params, test: String(s.test_id) })
          }
        />
      </Card>
      {/* key: при смене отбора — первая страница. */}
      <Rows key={writeParams('', params)} projectId={id} params={params} apply={apply} tests={tests} />
    </>
  )
}

/** Таблица тестируемых (FR-RJ-2); fixedTest — во вкладке тестирования, без выбора тестирования. */
export function Rows({ projectId, params, apply, tests, fixedTest }: {
  projectId: number
  params: ReportParams
  apply: (change: Partial<ReportParams>) => void
  tests: Schemas['TestStats'][]
  fixedTest?: number
}) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const certificates = can(me, 'reports.certificate')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const sort = (params.sort || 'full_name') as SortField | `-${SortField}`
  const query = {
    ...periodQuery(params),
    training_group: params.group || undefined,
    department: params.department || undefined,
    test_id: fixedTest ?? idParam(params.test),
    status: (params.status || undefined) as AssignmentStatus | undefined,
    q: params.q || undefined,
    sort,
    limit: pageSize,
    offset: (page - 1) * pageSize,
  }
  const list = useQuery({
    queryKey: ['reports', 'project-rows', projectId, query],
    queryFn: () => unwrap(api.GET('/reports/projects/{projectId}/rows', { params: { path: { projectId }, query } })),
    placeholderData: keepPreviousData,
  })
  const items = list.data?.items ?? []
  const personal = can(me, 'reports.personal')
  const details = can(me, 'reports.attempt_details')
  const brief = (b: Brief, name: string) => {
    return (
      <>
        {formatScore(b.percent)} %{' '}
        <Tag tone={b.passed ? 'success' : 'error'}>{t(b.passed ? 'results.verdict.passed' : 'results.verdict.failed')}</Tag>
        <div className="ui-muted">{formatDateTime(b.finished_at)}</div>
        {details && (
          <div className="fs-open">
            <OpenAttempt id={b.attempt_id} name={name} />
          </div>
        )}
      </>
    )
  }
  return (
    <Section card={fixedTest === undefined} title={t('report.rowsTitle', { total: list.data?.total ?? 0 })}>
      <div className="fs-filters">
        {fixedTest === undefined && (
          <Select<string>
            label={t('report.col.test')}
          allLabel={t('common.all')}
          value={params.test || undefined}
          onChange={(test) => apply({ test: test ?? '' })}
            options={tests.map((s) => ({ value: String(s.test_id), label: s.test_name ?? s.test_name_kk ?? '' }))}
          />
        )}
        <Select<AssignmentStatus>
          label={t('report.status')}
          allLabel={t('common.all')}
          value={(params.status || undefined) as AssignmentStatus | undefined}
          onChange={(status) => apply({ status: status ?? '' })}
          options={ASSIGNMENT_STATUSES.map((v) => ({ value: v, label: t(`assignments.status.${v}`) }))}
        />
        <SearchInput label={t('results.col.person')} placeholder={t('assignments.search')} defaultValue={params.q ?? ''} onSubmit={(q) => apply({ q })} />
        {(params.test || params.status || params.q) && (
          <Button size="sm" variant="quiet" onPress={() => apply({ test: '', status: '', q: '' })}>
            {t('common.clear')}
          </Button>
        )}
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table
          aria-label={t('report.rowsLabel')}
          className="ui-table"
          data-busy={list.isFetching || undefined}
          sortDescriptor={sort.startsWith('-') ? { column: sort.slice(1), direction: 'descending' } : { column: sort, direction: 'ascending' }}
          onSortChange={(d) => apply({ sort: d.direction === 'descending' ? `-${String(d.column)}` : String(d.column) })}
        >
          <TableHeader>
            <Column id="full_name" isRowHeader allowsSorting>
              {t('results.col.person')}
            </Column>
            <Column id="department" allowsSorting>
              {t('report.department')}
            </Column>
            {fixedTest === undefined && <Column id="test">{t('report.col.test')}</Column>}
            <Column id="last" allowsSorting>
              {t('report.col.last')}
            </Column>
            <Column id="best" allowsSorting>
              {t('report.col.best')}
            </Column>
            <Column id="attempts">{t('report.col.attempts')}</Column>
            <Column id="status" allowsSorting>
              {t('report.status')}
            </Column>
          </TableHeader>
          <TableBody items={items} renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('report.noData')}</div>}>
            {(r) => (
              <Row id={r.id}>
                <Cell>
                  {personal ? (
                    <AriaLink href={`/reports/examinees/${r.examinee_id}?project=${projectId}`} className="ui-link">
                      {r.full_name}
                    </AriaLink>
                  ) : (
                    r.full_name
                  )}
                  <div className="ui-muted">{[r.login, r.training_group].filter(Boolean).join(' · ')}</div>
                </Cell>
                <Cell>
                  {r.department ?? '—'}
                  {r.position && <div className="ui-muted">{r.position}</div>}
                </Cell>
                {fixedTest === undefined && <Cell>{r.test_name ?? r.test_name_kk}</Cell>}
                <Cell>{r.last ? brief(r.last, r.full_name) : '—'}</Cell>
                <Cell>
                  {r.best ? brief(r.best, r.full_name) : '—'}
                  {r.certificate && (
                    <div className="ui-muted">
                      {certificates ? (
                        <a href={certificateHref(r.certificate.id)} download className="ui-link">
                          {t('certificate.short', { number: r.certificate.number })}
                        </a>
                      ) : (
                        t('certificate.short', { number: r.certificate.number })
                      )}
                    </div>
                  )}
                </Cell>
                <Cell>
                  {t('report.attemptsOf', { used: r.attempts_used, total: r.attempts_total })}
                  {r.annulled_attempts > 0 && <div className="fs-annulled-mark">{t('report.annulledN', { n: r.annulled_attempts })}</div>}
                </Cell>
                <Cell>
                  <Tag tone={statusTone(r.status)}>{t(`assignments.status.${r.status}`)}</Tag>
                </Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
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
    </Section>
  )
}

/** Отдельной карточкой на странице проекта, заголовком — во вкладке тестирования. */
function Section({ card, title, children }: { card: boolean; title: string; children: React.ReactNode }) {
  if (card) return <Card title={title}>{children}</Card>
  return (
    <section>
      <h3>{title}</h3>
      {children}
    </section>
  )
}
