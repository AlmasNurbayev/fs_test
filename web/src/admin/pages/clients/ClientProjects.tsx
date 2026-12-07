import { zodResolver } from '@hookform/resolvers/zod'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useForm } from 'react-hook-form'
import { useLocation } from 'wouter'

import { api, isApiError, unwrap, type Client } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { projectSchema, type ProjectForm } from '@shared/schemas'

import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { Select } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { Pagination } from '../../ui/Pagination'
import { ProjectFields } from '../projects/ProjectFields'
import { emptyProject, PROJECT_FIELDS, projectBody } from '../projects/projectForm'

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
    <Card
      title={t('projects.title')}
      extra={
        manage &&
        client.is_active && (
          <Button variant="primary" onPress={() => setCreating(true)}>
            {t('projects.create')}
          </Button>
        )
      }
    >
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
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('projects.title')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column id="name" isRowHeader>
              {t('project.name')}
            </Column>
            <Column id="code">{t('project.code')}</Column>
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
                <Cell>{p.code}</Cell>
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
    </Card>
  )
}

function CreateProjectModal({ clientId, onClose }: { clientId: number; onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const { control, handleSubmit, setError } = useForm<ProjectForm>({
    resolver: zodResolver(projectSchema),
    defaultValues: emptyProject,
  })
  const create = useMutation({
    mutationFn: (v: ProjectForm) => unwrap(api.POST('/projects', { body: { client_id: clientId, ...projectBody(v) } })),
    onSuccess: async (p) => {
      await qc.invalidateQueries({ queryKey: ['projects'] })
      navigate(`/projects/${p.id}`)
    },
    onError: (err) => {
      applyServerErrors(err, setError, PROJECT_FIELDS, tryT)
      if (isApiError(err, 'already_exists')) setError('code', { type: 'server', message: t('project.codeTaken') })
    },
  })
  const showAlert = create.isError && !isApiError(create.error, 'validation_failed') && !isApiError(create.error, 'already_exists')

  return (
    <Modal
      isOpen
      title={t('projects.create')}
      onClose={onClose}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="create-project" loading={create.isPending}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      <form id="create-project" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
        <ProjectFields control={control} />
        {showAlert && <Alert tone="error" title={errorText(create.error, tryT)} />}
      </form>
    </Modal>
  )
}
