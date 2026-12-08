import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import { api, unwrap, type Client } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { Select } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { CreateProjectModal } from '../projects/CreateProjectModal'

const PAGE_SIZE = 20

/** Проекты клиента (FR-PT-1). Новый проект — только у активного клиента. */
export function ClientProjects({ client, manage }: { client: Client; manage: boolean }) {
  const { t, tryT } = useI18n()
  const [status, setStatus] = useState<'active' | 'archived' | undefined>('active')
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)
  const list = useQuery({
    queryKey: ['projects', { client: client.id, status, page }],
    queryFn: () =>
      unwrap(
        api.GET('/projects', {
          params: {
            query: {
              client_id: client.id,
              is_active: status === undefined ? undefined : status === 'active',
              limit: PAGE_SIZE,
              offset: (page - 1) * PAGE_SIZE,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })

  return (
    <>
      <div className="fs-filters">
        <Select<'active' | 'archived'>
          label={t('projects.filterStatus')}
          allLabel={t('common.all')}
          value={status}
          onChange={(v) => {
            setStatus(v)
            setPage(1)
          }}
          options={[
            { value: 'active', label: t('projects.statusActive') },
            { value: 'archived', label: t('projects.statusArchived') },
          ]}
        />
        {manage && client.is_active && (
          <div className="fs-filters__end">
            <Button variant="primary" onPress={() => setCreating(true)}>
              {t('projects.create')}
            </Button>
          </div>
        )}
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('projects.title')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column id="name" isRowHeader>
              {t('project.name')}
            </Column>
            <Column id="status">{t('clients.col.status')}</Column>
            <Column id="created_at">{t('clients.col.created')}</Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('projects.empty')}</div>}
          >
            {(p) => (
              <Row id={p.id} href={`/projects/${p.id}`}>
                <Cell>{p.name}</Cell>
                <Cell>{p.is_active ? <Tag tone="success">{t('projects.active')}</Tag> : <Tag>{t('projects.archived')}</Tag>}</Cell>
                <Cell>{formatDateTime(p.created_at)}</Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination page={page} pageSize={PAGE_SIZE} total={list.data?.total ?? 0} onChange={setPage} />
      {!client.is_active && <p className="ui-muted">{t('projects.clientArchived')}</p>}
      {creating && <CreateProjectModal clientId={client.id} onClose={() => setCreating(false)} />}
    </>
  )
}
