import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader, type Selection } from 'react-aria-components'
import { useLocation, useSearch } from 'wouter'

import { api, can, unwrap } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { ClientPicker } from '../../components/ClientPicker'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card } from '../../ui/Card'
import { SearchInput, Select, TextInput } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { SelectionMark } from '../../ui/SelectionMark'
import { AnnulDialog } from './AnnulDialog'
import { AnnulledMark, VerdictTag } from './marks'
import { OpenAttempt } from './OpenAttempt'
import {
  attemptsQuery,
  formatDuration,
  formatScore,
  parseResultsFilter,
  resultsHref,
  type AnnulledChoice,
  type ResultChoice,
  type ResultsFilter,
} from './resultUtils'

/**
 * Результаты: попытки доступных клиентов с фильтрами (FR-R-1). Аннулированные по умолчанию
 * показаны серой строкой с меткой (FR-AN-4). Фильтры — в адресе: из назначений, карточки
 * сотрудника и тестирования открывается список с нужным отбором. С правом на аннулирование
 * завершённые попытки можно отметить и аннулировать с одной причиной (FR-AN-1).
 */
export default function AttemptsPage() {
  const [, navigate] = useLocation()
  const filter = parseResultsFilter(useSearch())
  const apply = (change: Partial<ResultsFilter>) => navigate(resultsHref({ ...filter, ...change }), { replace: true })
  // key: при смене фильтра — первая страница.
  return <AttemptsList key={resultsHref(filter)} filter={filter} apply={apply} />
}

function AttemptsList({ filter, apply }: { filter: ResultsFilter; apply: (change: Partial<ResultsFilter>) => void }) {
  const { t, tryT } = useI18n()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const list = useQuery({
    queryKey: ['attempts', 'list', filter, page, pageSize],
    queryFn: () =>
      unwrap(api.GET('/attempts', { params: { query: { ...attemptsQuery(filter), limit: pageSize, offset: (page - 1) * pageSize } } })),
    placeholderData: keepPreviousData,
  })
  const projects = useQuery({
    queryKey: ['projects', { client: filter.client, all: true }],
    queryFn: () =>
      unwrap(api.GET('/projects', { params: { query: { client_id: filter.client === 'all' ? undefined : filter.client, limit: 200 } } })),
    enabled: filter.client !== 'all',
  })
  const items = list.data?.items ?? []
  const first = items[0]
  const me = useMe().data
  const annuls = can(me, 'attempts.annul')
  const details = can(me, 'reports.attempt_details')
  const [selected, setSelected] = useState<number[]>([])
  const [annulling, setAnnulling] = useState(false)
  // Отметить можно только завершённую и ещё не аннулированную попытку.
  const disabled = items.filter((a) => a.status !== 'finished' || a.annulment !== null).map((a) => a.id)
  const chosen = selected.filter((id) => items.some((a) => a.id === id) && !disabled.includes(id))
  const onSelectionChange = (keys: Selection) =>
    setSelected(keys === 'all' ? items.filter((a) => !disabled.includes(a.id)).map((a) => a.id) : [...keys].map(Number))
  // Отбор, пришедший по ссылке: показывается строкой с кнопкой «сбросить».
  const fixed = [
    filter.project !== undefined &&
      filter.client === 'all' && { key: 'project', label: t('results.ofProject', { name: first?.project_name ?? `№ ${filter.project}` }) },
    filter.test !== undefined && { key: 'test', label: t('results.ofTest', { name: first?.test_name ?? first?.test_name_kk ?? `№ ${filter.test}` }) },
    filter.assignment !== undefined && { key: 'assignment', label: t('results.ofAssignment', { id: filter.assignment }) },
    filter.examinee !== undefined && { key: 'examinee', label: t('results.ofExaminee', { name: first?.full_name ?? `№ ${filter.examinee}` }) },
    filter.group && { key: 'group', label: `${t('assign.group')}: ${filter.group}` },
  ].filter((x): x is { key: 'project' | 'test' | 'assignment' | 'examinee' | 'group'; label: string } => !!x)

  return (
    <Card title={t('results.title', { total: list.data?.total ?? 0 })}>
      {fixed.map((f) => (
        <p key={f.key} className="fs-row-actions">
          <span>{f.label}</span>
          <Button size="sm" variant="quiet" onPress={() => apply({ [f.key]: f.key === 'group' ? '' : undefined })}>
            {t('common.clear')}
          </Button>
        </p>
      ))}
      <div className="fs-filters fs-project-filters">
        <ClientPicker value={filter.client} onChange={(v) => apply({ client: v, project: undefined })} allowAll />
        {filter.client !== 'all' && (
          <Select<string>
            label={t('results.project')}
            allLabel={t('common.all')}
            value={filter.project === undefined ? undefined : String(filter.project)}
            onChange={(v) => apply({ project: v === undefined ? undefined : Number(v) })}
            options={(projects.data?.items ?? []).map((p) => ({ value: String(p.id), label: p.name }))}
          />
        )}
        <SearchInput label={t('results.col.person')} placeholder={t('assignments.search')} defaultValue={filter.q} onSubmit={(q) => apply({ q })} />
      </div>
      <div className="fs-filters">
        <TextInput type="date" name="from" label={t('results.from')} value={filter.from} onChange={(from) => apply({ from })} />
        <TextInput type="date" name="to" label={t('results.to')} value={filter.to} onChange={(to) => apply({ to })} />
        <Select<'in_progress' | 'finished'>
          label={t('results.status')}
          allLabel={t('common.all')}
          value={filter.status}
          onChange={(status) => apply({ status })}
          options={[
            { value: 'finished', label: t('results.status.finished') },
            { value: 'in_progress', label: t('results.status.in_progress') },
          ]}
        />
        <Select<ResultChoice>
          label={t('results.result')}
          allLabel={t('common.all')}
          value={filter.result}
          onChange={(result) => apply({ result })}
          options={[
            { value: 'passed', label: t('results.verdict.passed') },
            { value: 'failed', label: t('results.verdict.failed') },
          ]}
        />
        <Select<AnnulledChoice>
          label={t('results.annulled')}
          allLabel={t('results.annulled.all')}
          value={filter.annulled}
          onChange={(annulled) => apply({ annulled })}
          options={[
            { value: 'without', label: t('results.annulled.without') },
            { value: 'only', label: t('results.annulled.only') },
          ]}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      {chosen.length > 0 && (
        <div className="fs-bulk">
          <div className="fs-row-actions">
            <Button size="sm" variant="danger" onPress={() => setAnnulling(true)}>
              {t('annul.selected', { n: chosen.length })}
            </Button>
            <Button size="sm" variant="quiet" onPress={() => setSelected([])}>
              {t('question.unselect')}
            </Button>
          </div>
        </div>
      )}
      {annulling && (
        <AnnulDialog
          ids={chosen}
          onClose={() => {
            setAnnulling(false)
            setSelected([])
          }}
        />
      )}

      <div className="ui-table-wrap">
        <Table
          aria-label={t('nav.results')}
          className="ui-table"
          data-busy={list.isFetching || undefined}
          selectionMode={annuls ? 'multiple' : 'none'}
          selectedKeys={new Set(chosen)}
          disabledKeys={disabled}
          disabledBehavior="selection"
          onSelectionChange={onSelectionChange}
        >
          <TableHeader>
            {annuls && (
              <Column id="mark">
                <SelectionMark label={t('annul.selectAll')} />
              </Column>
            )}
            <Column id="person" isRowHeader>
              {t('results.col.person')}
            </Column>
            <Column id="test">{t('results.col.test')}</Column>
            <Column id="started">{t('results.col.started')}</Column>
            <Column id="spent">{t('results.col.spent')}</Column>
            <Column id="result">{t('results.col.result')}</Column>
            {details && (
              <Column id="open">
                <span className="visually-hidden">{t('results.col.open')}</span>
              </Column>
            )}
          </TableHeader>
          <TableBody
            items={items}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('results.empty')}</div>}
          >
            {(a) => (
              <Row id={a.id} className={a.annulment ? 'fs-annulled' : undefined}>
                {annuls && (
                  <Cell>
                    <SelectionMark label={t('annul.select', { name: a.full_name })} />
                  </Cell>
                )}
                <Cell>
                  {a.full_name}
                  <div className="ui-muted">{[a.login, a.department].filter(Boolean).join(' · ')}</div>
                </Cell>
                <Cell>
                  {a.test_name ?? a.test_name_kk}
                  <div className="ui-muted">{[a.client_name, a.project_name, a.training_group].filter(Boolean).join(' · ')}</div>
                </Cell>
                <Cell>
                  {formatDateTime(a.started_at)}
                  <div className="ui-muted">{t('results.attemptNo', { n: a.number })}</div>
                </Cell>
                <Cell>{formatDuration(a.spent_sec)}</Cell>
                <Cell>
                  {a.status === 'finished' && (
                    <div className="fs-score">
                      {t('results.score', { score: formatScore(a.score), max: formatScore(a.max_score), percent: formatScore(a.percent) })}
                    </div>
                  )}
                  <VerdictTag attempt={a} />
                  {a.annulment && <AnnulledMark annulment={a.annulment} />}
                </Cell>
                {details && (
                  <Cell>
                    <OpenAttempt id={a.id} name={a.full_name} number={a.number} />
                  </Cell>
                )}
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
    </Card>
  )
}
