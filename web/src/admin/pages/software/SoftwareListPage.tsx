import { zodResolver } from '@hookform/resolvers/zod'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useForm } from 'react-hook-form'
import { useLocation } from 'wouter'

import { api, can, isApiError, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { softwareSchema, type SoftwareForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { Pagination } from '../../ui/Pagination'
import { SoftwareFields } from './SoftwareFields'
import { SOFTWARE_FIELDS } from './softwareForm'

const PAGE_SIZE = 50

/** Справочник ПО (FR-PT-7): ведёт методист и администратор, читают все внутренние роли. */
export default function SoftwareListPage() {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<'active' | 'archived' | undefined>('active')
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)
  const list = useQuery({
    queryKey: ['software', { q, status, page }],
    queryFn: () =>
      unwrap(
        api.GET('/software', {
          params: {
            query: {
              q: q || undefined,
              is_active: status === undefined ? undefined : status === 'active',
              limit: PAGE_SIZE,
              offset: (page - 1) * PAGE_SIZE,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })
  const reset = <V,>(set: (v: V) => void) => (v: V) => {
    set(v)
    setPage(1)
  }

  return (
    <Card
      title={t('software.title')}
      extra={
        can(me, 'catalog.manage') && (
          <Button variant="primary" onPress={() => setCreating(true)}>
            {t('software.create')}
          </Button>
        )
      }
    >
      <div className="fs-filters">
        <SearchInput label={t('common.search')} placeholder={t('software.search')} onSubmit={reset(setQ)} />
        <Select<'active' | 'archived'>
          label={t('software.filterStatus')}
          allLabel={t('common.all')}
          value={status}
          onChange={reset(setStatus)}
          options={[
            { value: 'active', label: t('software.statusActive') },
            { value: 'archived', label: t('software.statusArchived') },
          ]}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('software.title')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column id="name" isRowHeader>
              {t('software.name')}
            </Column>
            <Column id="short_name">{t('software.shortName')}</Column>
            <Column id="versions">{t('software.versionsCount')}</Column>
            <Column id="status">{t('clients.col.status')}</Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('software.empty')}</div>}
          >
            {(s) => (
              <Row id={s.id} href={`/software/${s.id}`}>
                <Cell>{s.name}</Cell>
                <Cell>{s.short_name}</Cell>
                <Cell>{s.versions_count}</Cell>
                <Cell>{s.is_active ? <Tag tone="success">{t('software.active')}</Tag> : <Tag>{t('software.archived')}</Tag>}</Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination page={page} pageSize={PAGE_SIZE} total={list.data?.total ?? 0} onChange={setPage} />
      {creating && <CreateSoftwareModal onClose={() => setCreating(false)} />}
    </Card>
  )
}

function CreateSoftwareModal({ onClose }: { onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const { control, handleSubmit, setError } = useForm<SoftwareForm>({
    resolver: zodResolver(softwareSchema),
    defaultValues: { name: '', short_name: '', is_active: true },
  })
  const create = useMutation({
    mutationFn: (v: SoftwareForm) => unwrap(api.POST('/software', { body: { name: v.name, short_name: v.short_name } })),
    onSuccess: async (s) => {
      await qc.invalidateQueries({ queryKey: ['software'] })
      navigate(`/software/${s.id}`)
    },
    onError: (err) => {
      applyServerErrors(err, setError, SOFTWARE_FIELDS, tryT)
      if (isApiError(err, 'already_exists')) setError('name', { type: 'server', message: t('software.taken') })
    },
  })
  const showAlert = create.isError && !isApiError(create.error, 'validation_failed') && !isApiError(create.error, 'already_exists')

  return (
    <Modal
      isOpen
      title={t('software.create')}
      onClose={onClose}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="create-software" loading={create.isPending}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      <form id="create-software" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
        <SoftwareFields control={control} />
        {showAlert && <Alert tone="error" title={errorText(create.error, tryT)} />}
      </form>
    </Modal>
  )
}
