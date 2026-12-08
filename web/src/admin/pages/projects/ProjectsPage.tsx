import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useLocation, useSearch } from 'wouter'

import { api, can, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { useMe } from '@shared/session'

import { ClientPicker } from '../../components/ClientPicker'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { CreateProjectModal } from './CreateProjectModal'
import { parseProjectsFilter, projectsHref, type ProjectsFilter, type ProjectsStatus } from './projectsFilter'

type SortField = 'name' | 'client' | 'created_at'
type Sort = SortField | `-${SortField}`

/**
 * Проекты всех доступных клиентов (FR-PT-1, NFR-P-5): фильтры по клиенту, статусу и названию.
 * Фильтры хранятся в адресе, чтобы «назад» из проекта возвращал тот же список.
 */
export default function ProjectsPage() {
  const [, navigate] = useLocation()
  const filter = parseProjectsFilter(useSearch())
  const apply = (change: Partial<ProjectsFilter>) => navigate(projectsHref({ ...filter, ...change }), { replace: true })
  // key: при смене фильтра — снова первая страница.
  return <ProjectsList key={projectsHref(filter)} filter={filter} apply={apply} />
}

function ProjectsList({ filter, apply }: { filter: ProjectsFilter; apply: (change: Partial<ProjectsFilter>) => void }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [sort, setSort] = useState<Sort>('name')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [adding, setAdding] = useState(false)
  const { client, status, q } = filter
  const list = useQuery({
    queryKey: ['projects', 'all', { client, status, q, sort, page, pageSize }],
    queryFn: () =>
      unwrap(
        api.GET('/projects', {
          params: {
            query: {
              client_id: client === 'all' ? undefined : client,
              is_active: status === undefined ? undefined : status === 'active',
              q: q || undefined,
              sort,
              limit: pageSize,
              offset: (page - 1) * pageSize,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })
  // Новый проект — только у выбранного действующего клиента (FR-ARC-1).
  const chosen = useQuery({
    queryKey: ['clients', client],
    queryFn: () => unwrap(api.GET('/clients/{clientId}', { params: { path: { clientId: client === 'all' ? 0 : client } } })),
    enabled: client !== 'all',
  })
  const manage = can(me, 'clients.manage')

  return (
    <Card
      title={t('projects.listTitle', { total: list.data?.total ?? 0 })}
      extra={
        manage &&
        (client === 'all' ? (
          <span className="ui-muted">{t('projects.addHint')}</span>
        ) : (
          chosen.data?.is_active && (
            <Button variant="primary" onPress={() => setAdding(true)}>
              {t('projects.create')}
            </Button>
          )
        ))
      }
    >
      <div className="fs-filters fs-project-filters">
        <ClientPicker value={client} onChange={(v) => apply({ client: v })} allowAll />
        <Select<ProjectsStatus>
          label={t('projects.filterStatus')}
          allLabel={t('common.all')}
          value={status}
          onChange={(v) => apply({ status: v })}
          options={[
            { value: 'active', label: t('projects.statusActive') },
            { value: 'archived', label: t('projects.statusArchived') },
          ]}
        />
        <SearchInput label={t('project.name')} placeholder={t('projects.search')} defaultValue={q} onSubmit={(v) => apply({ q: v })} />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table
          aria-label={t('nav.projects')}
          className="ui-table"
          data-busy={list.isFetching || undefined}
          sortDescriptor={
            sort.startsWith('-') ? { column: sort.slice(1), direction: 'descending' } : { column: sort, direction: 'ascending' }
          }
          onSortChange={(d) => {
            setSort(d.direction === 'descending' ? `-${d.column as SortField}` : (d.column as SortField))
            setPage(1)
          }}
        >
          <TableHeader>
            <Column id="name" isRowHeader allowsSorting>
              {t('project.name')}
            </Column>
            <Column id="client" allowsSorting>
              {t('tests.col.client')}
            </Column>
            <Column id="status">{t('clients.col.status')}</Column>
            <Column id="created_at" allowsSorting>
              {t('clients.col.created')}
            </Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('projects.empty')}</div>}
          >
            {(p) => (
              <Row id={p.id} href={`/projects/${p.id}`}>
                <Cell>{p.name}</Cell>
                <Cell>{p.client_name}</Cell>
                <Cell>{p.is_active ? <Tag tone="success">{t('projects.active')}</Tag> : <Tag>{t('projects.archived')}</Tag>}</Cell>
                <Cell>{formatDateTime(p.created_at)}</Cell>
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
      {adding && client !== 'all' && <CreateProjectModal clientId={client} onClose={() => setAdding(false)} />}
    </Card>
  )
}
