import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Link as AriaLink, Cell, Checkbox, Column, Row, Table, TableBody, TableHeader, type Selection } from 'react-aria-components'
import { useLocation, useSearch } from 'wouter'

import { api, can, unwrap, type Assignment, type AssignmentStatus } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { ClientPicker } from '../../components/ClientPicker'
import { downloadCsv } from '../../csv'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { CopyButton } from '../../ui/CopyButton'
import { SearchInput, Select } from '../../ui/inputs'
import { ConfirmButton } from '../../ui/overlays'
import { Pagination } from '../../ui/Pagination'
import { toast } from '../../ui/toast'
import {
  ASSIGNMENT_STATUSES,
  assignmentsHref,
  formatInZone,
  linksCsv,
  parseAssignmentsFilter,
  rejectedItems,
  statusTone,
  type AssignmentsFilter,
} from './assignmentUtils'
import { ExtendModal } from './ExtendModal'

/**
 * Назначения доступных клиентов (FR-AS-5): статусы, ссылки, отзыв, дополнительная попытка и
 * продление. Фильтры — в адресе: со страницы тестирования открывается `?test=ID`.
 */
export default function AssignmentsPage() {
  const [, navigate] = useLocation()
  const filter = parseAssignmentsFilter(useSearch())
  const apply = (change: Partial<AssignmentsFilter>) => navigate(assignmentsHref({ ...filter, ...change }), { replace: true })
  // key: при смене фильтра — первая страница и без отметок.
  return <AssignmentsList key={assignmentsHref(filter)} filter={filter} apply={apply} />
}

function filterQuery(f: AssignmentsFilter) {
  return {
    test_id: f.test,
    client_id: f.client === 'all' ? undefined : f.client,
    status: f.status,
    training_group: f.group || undefined,
    q: f.q || undefined,
  }
}

/**
 * Назначения одного тестирования — вкладка карточки тестирования; отбор не пишется в адрес.
 * canAssign — можно добавить назначение (опубликовано, проект действует, правки сохранены).
 */
export function TestAssignments({ testId, canAssign }: { testId: number; canAssign: boolean }) {
  const [filter, setFilter] = useState<AssignmentsFilter>({ test: testId, client: 'all', status: undefined, group: '', q: '' })
  const apply = (change: Partial<AssignmentsFilter>) => setFilter((f) => ({ ...f, ...change, test: testId }))
  // key: при смене фильтра — первая страница и без отметок.
  return <AssignmentsList key={assignmentsHref(filter)} filter={filter} apply={apply} embedded canAssign={canAssign} />
}

/** Обёртка списка: на своей странице — карточка, во вкладке — без неё. */
function Frame({ embedded, title, extra, children }: { embedded?: boolean; title: string; extra?: ReactNode; children: ReactNode }) {
  if (!embedded) {
    return (
      <Card title={title} extra={extra}>
        {children}
      </Card>
    )
  }
  return (
    <>
      <div className="fs-row-actions fs-embedded-head">
        <span className="ui-muted">{title}</span>
        {extra}
      </div>
      {children}
    </>
  )
}

function AssignmentsList({ filter, apply, embedded, canAssign = true }: {
  filter: AssignmentsFilter
  apply: (change: Partial<AssignmentsFilter>) => void
  embedded?: boolean
  canAssign?: boolean
}) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const me = useMe().data
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [selected, setSelected] = useState<number[]>([])
  const [extending, setExtending] = useState(false)
  const [rejected, setRejected] = useState<unknown>(null)
  const list = useQuery({
    queryKey: ['assignments', 'list', filter, page, pageSize],
    queryFn: () =>
      unwrap(api.GET('/assignments', { params: { query: { ...filterQuery(filter), limit: pageSize, offset: (page - 1) * pageSize } } })),
    placeholderData: keepPreviousData,
  })
  const test = useQuery({
    queryKey: ['tests', filter.test],
    queryFn: () => unwrap(api.GET('/tests/{testId}', { params: { path: { testId: filter.test ?? 0 } } })),
    enabled: filter.test !== undefined && !embedded && can(me, 'tests.manage'),
  })

  const items = list.data?.items ?? []
  const chosen = items.filter((a) => selected.includes(a.id))
  const ids = chosen.map((a) => a.id)
  const refresh = async () => {
    await Promise.all([qc.invalidateQueries({ queryKey: ['assignments'] }), qc.invalidateQueries({ queryKey: ['tests'] })])
  }
  const done = async (message: string) => {
    setSelected([])
    setRejected(null)
    await refresh()
    toast.success(message)
  }

  const bulk = useMutation({
    mutationFn: (action: 'revoke' | 'extra-attempt') =>
      unwrap(api.POST(`/assignments/${action}`, { body: { assignment_ids: ids } })),
    onMutate: () => setRejected(null),
    onSuccess: (_, action) => done(t(`assignments.done.${action}`)),
    onError: setRejected,
  })
  const link = useMutation({
    mutationFn: ({ id, action }: { id: number; action: 'replace' | 'revoke' }) => {
      const path = { params: { path: { assignmentId: id } } }
      return unwrap(action === 'replace' ? api.POST('/assignments/{assignmentId}/link', path) : api.DELETE('/assignments/{assignmentId}/link', path))
    },
    onSuccess: async (_, { action }) => {
      await refresh()
      toast.success(t(`assignments.link.done.${action}`))
    },
    onError: (err) => {
      const reason = rejectedItems(err)[0]
      toast.error(reason ? fieldText(`assignment_${reason.code}`, tryT) : errorText(err, tryT))
    },
  })
  // Все ссылки по фильтру, а не только на странице.
  const csv = useMutation({
    mutationFn: async () => {
      const all: Assignment[] = []
      for (let offset = 0; ; offset += 200) {
        const part = await unwrap(api.GET('/assignments', { params: { query: { ...filterQuery(filter), limit: 200, offset } } }))
        all.push(...part.items)
        if (offset + 200 >= part.total) return all
      }
    },
    onSuccess: (all) => {
      const header = [t('assignments.col.person'), t('user.login'), t('assign.group'), t('assign.endsAt'), t('assignments.col.link')]
      downloadCsv('links.csv', linksCsv(header, all))
    },
    onError: (err) => toast.error(errorText(err, tryT)),
  })

  const reasons = rejectedItems(rejected).filter((p) => ids.includes(p.id))
  const name = (id: number) => chosen.find((a) => a.id === id)?.full_name ?? ''
  const onSelectionChange = (keys: Selection) => setSelected(keys === 'all' ? items.map((a) => a.id) : [...keys].map(Number))

  return (
    <Frame
      embedded={embedded}
      title={t('assignments.title', { total: list.data?.total ?? 0 })}
      extra={
        canAssign && (
          <Button variant="primary" onPress={() => navigate(filter.test ? `/assignments/new?test=${filter.test}` : '/assignments/new')}>
            {t('assignments.create')}
          </Button>
        )
      }
    >
      {filter.test !== undefined && !embedded && (
        <p className="fs-row-actions">
          <span>
            {t('assignments.ofTest')}{' '}
            <AriaLink href={`/tests/${filter.test}`} className="ui-link">
              {test.data?.name ?? test.data?.name_kk ?? items[0]?.test_name ?? `№ ${filter.test}`}
            </AriaLink>
          </span>
          <Button size="sm" variant="quiet" onPress={() => apply({ test: undefined })}>
            {t('assignments.allTests')}
          </Button>
        </p>
      )}
      <div className="fs-filters fs-project-filters">
        {filter.test === undefined && <ClientPicker value={filter.client} onChange={(v) => apply({ client: v })} allowAll />}
        <Select<AssignmentStatus>
          label={t('assignments.col.status')}
          allLabel={t('common.all')}
          value={filter.status}
          onChange={(status) => apply({ status })}
          options={ASSIGNMENT_STATUSES.map((v) => ({ value: v, label: t(`assignments.status.${v}`) }))}
        />
        <SearchInput label={t('assignments.col.person')} placeholder={t('assignments.search')} defaultValue={filter.q} onSubmit={(q) => apply({ q })} />
        <Button loading={csv.isPending} isDisabled={!list.data?.total} onPress={() => csv.mutate()}>
          {t('assignments.csv')}
        </Button>
      </div>
      {filter.group && (
        <p className="fs-row-actions">
          <span>
            {t('assign.group')}: <strong>{filter.group}</strong>
          </span>
          <Button size="sm" variant="quiet" onPress={() => apply({ group: '' })}>
            {t('common.clear')}
          </Button>
        </p>
      )}
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}

      {chosen.length > 0 && (
        <div className="fs-bulk">
          <div className="fs-row-actions">
            <strong>{t('assignments.selected', { n: chosen.length })}</strong>
            <Button size="sm" onPress={() => setExtending(true)}>
              {t('assignments.extend')}
            </Button>
            <ConfirmButton size="sm" variant="secondary" question={t('assignments.extraConfirm', { n: chosen.length })} onConfirm={() => bulk.mutate('extra-attempt')}>
              {t('assignments.extra')}
            </ConfirmButton>
            <ConfirmButton size="sm" question={t('assignments.revokeConfirm', { n: chosen.length })} onConfirm={() => bulk.mutate('revoke')}>
              {t('assignments.revoke')}
            </ConfirmButton>
            <Button size="sm" variant="quiet" onPress={() => setSelected([])}>
              {t('question.unselect')}
            </Button>
          </div>
          {bulk.isError && reasons.length === 0 && <Alert tone="error" title={errorText(bulk.error, tryT)} />}
          {reasons.length > 0 && (
            <Alert tone="error" title={t('error.assignments_rejected')}>
              <ul className="fs-answers">
                {reasons.map((p) => (
                  <li key={p.id}>
                    {name(p.id)} — {fieldText(`assignment_${p.code}`, tryT)}
                  </li>
                ))}
              </ul>
              <Button size="sm" onPress={() => setSelected(ids.filter((id) => !reasons.some((p) => p.id === id)))}>
                {t('assignments.unselectProblems')}
              </Button>
            </Alert>
          )}
        </div>
      )}

      <div className="ui-table-wrap">
        <Table
          aria-label={t('nav.assignments')}
          className="ui-table"
          data-busy={list.isFetching || undefined}
          selectionMode="multiple"
          selectedKeys={new Set(ids)}
          onSelectionChange={onSelectionChange}
        >
          <TableHeader>
            <Column id="mark">
              <Mark label={t('assignments.selectAll')} />
            </Column>
            <Column id="person" isRowHeader>
              {t('assignments.col.person')}
            </Column>
            <Column id="test">{t('assignments.col.test')}</Column>
            <Column id="ends">{t('assignments.col.ends')}</Column>
            <Column id="status">{t('assignments.col.status')}</Column>
            <Column id="link">{t('assignments.col.link')}</Column>
          </TableHeader>
          <TableBody
            items={items}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('assignments.empty')}</div>}
          >
            {(a) => (
              <Row id={a.id}>
                <Cell>
                  <Mark label={t('assignments.select', { name: a.full_name })} />
                </Cell>
                <Cell>
                  <AriaLink href={`/examinees/${a.examinee_id}`} className="ui-link">
                    {a.full_name}
                  </AriaLink>
                  <div className="ui-muted">{[a.login, a.department].filter(Boolean).join(' · ')}</div>
                  {!a.access_active && <Tag tone="warning">{t('assignments.blocked')}</Tag>}
                </Cell>
                <Cell>
                  <AriaLink href={`/tests/${a.test_id}`} className="ui-link">
                    {a.test_name ?? a.test_name_kk}
                  </AriaLink>
                  <div className="ui-muted">{a.client_name}</div>
                  {a.training_group && (
                    <Button size="sm" variant="quiet" onPress={() => apply({ group: a.training_group ?? '' })}>
                      {a.training_group}
                    </Button>
                  )}
                </Cell>
                <Cell>
                  {formatInZone(a.ends_at, a.time_zone)}
                  <div className="ui-muted">{a.time_zone}</div>
                </Cell>
                <Cell>
                  <Tag tone={statusTone(a.status)}>{t(`assignments.status.${a.status}`)}</Tag>
                  <div className="ui-muted fs-nowrap">
                    {t('assignments.attemptsUsed', { used: a.used_attempts, total: a.max_attempts + a.extra_attempts })}
                    {a.used_attempts > 0 && can(me, 'reports.personal') && (
                      <>
                        {' · '}
                        <AriaLink href={`/results?assignment=${a.id}`} className="ui-link">
                          {t('results.ofAssignmentLink')}
                        </AriaLink>
                      </>
                    )}
                  </div>
                  {a.questions_short && <div className="fs-warning">{t('assignments.questionsShort')}</div>}
                </Cell>
                <Cell>
                  {a.access_method === 'password' ? (
                    <span className="ui-muted">{t('assign.byPassword')}</span>
                  ) : (
                    <LinkActions assignment={a} onAction={(action) => link.mutate({ id: a.id, action })} />
                  )}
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
        onChange={(n) => {
          setPage(n)
          setSelected([])
        }}
        onPageSizeChange={(n) => {
          setPageSize(n)
          setPage(1)
          setSelected([])
        }}
      />
      {extending && (
        <ExtendModal
          selected={chosen}
          onClose={() => setExtending(false)}
          onDone={() => {
            setExtending(false)
            void done(t('assignments.done.extend'))
          }}
          onRejected={(err) => {
            setExtending(false)
            setRejected(err)
          }}
        />
      )}
    </Frame>
  )
}

/** Действующую ссылку копируют, заменяют или отзывают (FR-AS-6, решение 94). */
function LinkActions({ assignment: a, onAction }: { assignment: Assignment; onAction: (action: 'replace' | 'revoke') => void }) {
  const { t } = useI18n()
  const open = a.status === 'not_started' || a.status === 'failed' || a.status === 'annulled' || a.status === 'passed'
  if (a.link) {
    return (
      <div className="fs-link-actions">
        {a.link.url && <CopyButton text={a.link.url} />}
        {a.status !== 'in_progress' && a.status !== 'expired' && (
          <>
            <ConfirmButton size="sm" variant="quiet" question={t('assignments.link.replaceConfirm')} onConfirm={() => onAction('replace')}>
              {t('assignments.link.replace')}
            </ConfirmButton>
            <ConfirmButton size="sm" variant="quiet" question={t('assignments.link.revokeConfirm')} onConfirm={() => onAction('revoke')}>
              {t('assignments.link.revoke')}
            </ConfirmButton>
          </>
        )}
      </div>
    )
  }
  // Ссылки нет, а попытка не использована: её отозвали — можно выдать новую.
  if (open && a.used_attempts < a.max_attempts + a.extra_attempts) {
    return (
      <Button size="sm" onPress={() => onAction('replace')}>
        {t('assignments.link.issue')}
      </Button>
    )
  }
  return <span className="ui-muted">—</span>
}

function Mark({ label }: { label: string }) {
  return (
    <Checkbox slot="selection" className="ui-checkbox" aria-label={label}>
      <span className="ui-checkbox__box" aria-hidden="true" />
    </Checkbox>
  )
}
