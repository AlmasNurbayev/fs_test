import { zodResolver } from '@hookform/resolvers/zod'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader, type SortDescriptor } from 'react-aria-components'
import { useForm } from 'react-hook-form'
import { useLocation } from 'wouter'

import { api, can, isApiError, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { clientSchema, type ClientForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { Pagination } from '../../ui/Pagination'
import { ClientFields } from './ClientFields'
import { CLIENT_FIELDS, clientBody, emptyClient } from './clientForm'


type SortField = 'name' | 'code' | 'created_at'
type Sort = SortField | `-${SortField}`

function toSort(d: SortDescriptor): Sort {
  const field = d.column as SortField
  return d.direction === 'descending' ? `-${field}` : field
}

function toDescriptor(s: Sort): SortDescriptor {
  return s.startsWith('-')
    ? { column: s.slice(1), direction: 'descending' }
    : { column: s, direction: 'ascending' }
}

/** Клиенты (FR-CL-2): серверные поиск, фильтр, сортировка и пагинация (NFR-P-5). */
export default function ClientsPage() {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<'active' | 'archived' | undefined>('active')
  const [sort, setSort] = useState<Sort>('name')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [creating, setCreating] = useState(false)

  const list = useQuery({
    queryKey: ['clients', { q, status, sort, page, pageSize }],
    queryFn: () =>
      unwrap(
        api.GET('/clients', {
          params: {
            query: {
              q: q || undefined,
              is_active: status === undefined ? undefined : status === 'active',
              sort,
              limit: pageSize,
              offset: (page - 1) * pageSize,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })
  // Новый фильтр или сортировка — снова с первой страницы.
  const reset = <V,>(set: (v: V) => void) => (v: V) => {
    set(v)
    setPage(1)
  }

  return (
    <Card
      title={t('clients.title')}
      extra={
        can(me, 'clients.manage') && (
          <Button variant="primary" onPress={() => setCreating(true)}>
            {t('clients.create')}
          </Button>
        )
      }
    >
      <div className="fs-filters">
        <SearchInput label={t('common.search')} placeholder={t('clients.search')} onSubmit={reset(setQ)} />
        <Select<'active' | 'archived'>
          label={t('clients.filterStatus')}
          allLabel={t('common.all')}
          value={status}
          onChange={reset(setStatus)}
          options={[
            { value: 'active', label: t('clients.statusActive') },
            { value: 'archived', label: t('clients.statusArchived') },
          ]}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table
          aria-label={t('clients.title')}
          className="ui-table"
          data-busy={list.isFetching || undefined}
          sortDescriptor={toDescriptor(sort)}
          onSortChange={(d) => reset(setSort)(toSort(d))}
        >
          <TableHeader>
            <Column id="name" isRowHeader allowsSorting>
              {t('clients.col.name')}
            </Column>
            <Column id="code" allowsSorting>
              {t('clients.col.code')}
            </Column>
            <Column id="contact">{t('clients.col.contact')}</Column>
            <Column id="status">{t('clients.col.status')}</Column>
            <Column id="created_at" allowsSorting>
              {t('clients.col.created')}
            </Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('clients.empty')}</div>}
          >
            {(c) => (
              <Row id={c.id} href={`/clients/${c.id}`}>
                <Cell>{c.name}</Cell>
                <Cell>{c.code}</Cell>
                <Cell>{[c.contact_name, c.phone, c.email].filter(Boolean).join(', ') || '—'}</Cell>
                <Cell>{c.is_active ? <Tag tone="success">{t('clients.active')}</Tag> : <Tag>{t('clients.archived')}</Tag>}</Cell>
                <Cell>{formatDateTime(c.created_at)}</Cell>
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
      {creating && <CreateClientModal onClose={() => setCreating(false)} />}
    </Card>
  )
}

function CreateClientModal({ onClose }: { onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const { control, handleSubmit, setError } = useForm<ClientForm>({
    resolver: zodResolver(clientSchema),
    defaultValues: emptyClient,
  })
  const create = useMutation({
    mutationFn: (v: ClientForm) => unwrap(api.POST('/clients', { body: clientBody(v) })),
    onSuccess: async (c) => {
      await qc.invalidateQueries({ queryKey: ['clients'] })
      navigate(`/clients/${c.id}`)
    },
    onError: (err) => {
      applyServerErrors(err, setError, CLIENT_FIELDS, tryT)
      if (isApiError(err, 'already_exists')) setError('code', { type: 'server', message: t('error.already_exists') })
    },
  })
  const showAlert = create.isError && !isApiError(create.error, 'validation_failed') && !isApiError(create.error, 'already_exists')

  return (
    <Modal
      isOpen
      title={t('clients.create')}
      onClose={onClose}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="create-client" loading={create.isPending}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      <form id="create-client" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
        <ClientFields control={control} />
        {showAlert && <Alert tone="error" title={errorText(create.error, tryT)} />}
      </form>
    </Modal>
  )
}
