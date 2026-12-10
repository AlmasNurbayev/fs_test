import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link, useLocation, useSearch } from 'wouter'

import { api, can, canReadProjects, isApiError, unwrap, type Client } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { clientSchema, type ClientForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { SwitchField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { ConfirmButton, Modal } from '../../ui/overlays'
import { Tabs } from '../../ui/Tabs'
import { toast } from '../../ui/toast'
import { ClientFields } from './ClientFields'
import { ClientManagers } from './ClientManagers'
import { ClientProjects } from './ClientProjects'
import { ClientQuestions } from './ClientQuestions'
import { ClientResults } from './ClientResults'
import { CLIENT_FIELDS, clientBody, clientToForm } from './clientForm'

/**
 * Карточка клиента на вкладках: основные данные (правка, архивация и удаление — FR-CL-1,
 * FR-CL-3; методист только смотрит), менеджеры клиента — администратору (решение 114), проекты (FR-PT-1) и вопросы с отключением для клиента
 * (FR-Q-10), сводка результатов (FR-CL-6). `?tab=projects|questions|results` открывает нужную.
 */
export default function ClientPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const tab = new URLSearchParams(useSearch()).get('tab') ?? undefined
  const client = useQuery({
    queryKey: ['clients', id],
    queryFn: () => unwrap(api.GET('/clients/{clientId}', { params: { path: { clientId: id } } })),
  })
  const back = (
    <Link href="/clients" className="ui-link">
      {t('common.back')}
    </Link>
  )

  if (client.isLoading) return <Loading label={t('common.loading')} />
  if (client.isError || !client.data) return <Result title={errorText(client.error, tryT)} actions={back} />
  const c = client.data
  const manage = can(me, 'clients.manage')
  const main = (
    <>
      <p className="ui-muted">
        {t('client.createdAt', { at: formatDateTime(c.created_at) })} ·{' '}
        {c.is_active ? <Tag tone="success">{t('clients.active')}</Tag> : <Tag>{t('clients.archived')}</Tag>}
        {manage && (
          <>
            {' · '}
            <Link href={`/examinees?client=${c.id}`} className="ui-link">
              {t('client.examinees')}
            </Link>
          </>
        )}
      </p>
      {manage ? <EditClientForm key={c.updated_at} client={c} /> : <ClientDetails client={c} />}
      {can(me, 'users.manage') && <ClientManagers clientId={c.id} />}
      {manage && <ClientActions client={c} />}
    </>
  )
  return (
    <Card title={t('client.editTitle', { name: c.name })} extra={back}>
      {canReadProjects(me) ? (
        // key: при переходе к другому клиенту — снова первая вкладка и чистые формы.
        <Tabs
          key={c.id}
          label={t('client.tabs')}
          defaultId={tab}
          items={[
            { id: 'main', title: t('client.tabMain'), content: main },
            { id: 'projects', title: t('client.tabProjects'), content: <ClientProjects client={c} manage={manage} /> },
            ...(can(me, 'questions.manage')
              ? [{ id: 'questions', title: t('client.tabQuestions'), content: <ClientQuestions clientId={c.id} /> }]
              : []),
            ...(can(me, 'reports.project')
              ? [{ id: 'results', title: t('client.tabResults'), content: <ClientResults clientId={c.id} /> }]
              : []),
          ]}
        />
      ) : (
        main
      )}
    </Card>
  )
}

function ClientDetails({ client: c }: { client: Client }) {
  const { t } = useI18n()
  const rows: [string, string | null][] = [
    [t('client.code'), c.code],
    [t('client.inn'), c.inn],
    [t('client.contactName'), c.contact_name],
    [t('client.email'), c.email],
    [t('client.phone'), c.phone],
    [t('client.note'), c.note],
  ]
  return (
    <dl className="fs-details">
      {rows.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value ?? '—'}</dd>
        </div>
      ))}
    </dl>
  )
}

function EditClientForm({ client }: { client: Client }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  // Архивация уносит в архив проекты и материалы клиента — сначала подтверждение (FR-CL-3).
  const [confirmArchive, setConfirmArchive] = useState<ClientForm | null>(null)
  const { control, handleSubmit, setError, reset } = useForm<ClientForm>({
    resolver: zodResolver(clientSchema),
    defaultValues: clientToForm(client),
  })
  useEffect(() => reset(clientToForm(client)), [client, reset])

  const save = useMutation({
    mutationFn: (v: ClientForm) =>
      unwrap(
        api.PUT('/clients/{clientId}', {
          params: { path: { clientId: client.id } },
          body: { ...clientBody(v), is_active: v.is_active },
        }),
      ),
    onSuccess: async (c) => {
      qc.setQueryData(['clients', client.id], c)
      await qc.invalidateQueries({ queryKey: ['clients'] })
      // Архивация блокирует сотрудников клиента (решение 67) — их списки устарели.
      if (!c.is_active && client.is_active) await qc.invalidateQueries({ queryKey: ['examinees'] })
      // …и уносит в архив его проекты (FR-CL-3).
      if (c.is_active !== client.is_active) await qc.invalidateQueries({ queryKey: ['projects'] })
      if (c.is_active === client.is_active) toast.success(t('common.saved'))
      else toast.success(c.is_active ? t('client.restored') : t('client.archived'))
      navigate('/clients')
    },
    onError: (err) => {
      setConfirmArchive(null)
      applyServerErrors(err, setError, CLIENT_FIELDS, tryT)
      if (isApiError(err, 'already_exists')) setError('code', { type: 'server', message: t('error.already_exists') })
    },
  })
  const submit = (v: ClientForm) => (client.is_active && !v.is_active ? setConfirmArchive(v) : save.mutate(v))
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed') && !isApiError(save.error, 'already_exists')

  return (
    <form noValidate onSubmit={handleSubmit(submit)} className="fs-narrow-form">
      <ClientFields control={control} />
      <SwitchField control={control} name="is_active" label={t('client.active')} hint={t('client.activeHint')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
      <Modal
        isOpen={confirmArchive !== null}
        title={t('client.archiveTitle')}
        onClose={() => setConfirmArchive(null)}
        footer={
          <>
            <Button onPress={() => setConfirmArchive(null)}>{t('common.cancel')}</Button>
            <Button variant="danger" loading={save.isPending} onPress={() => confirmArchive && save.mutate(confirmArchive)}>
              {t('client.archive')}
            </Button>
          </>
        }
      >
        <p>{t('client.archiveConfirm')}</p>
        {confirmArchive !== null && <ArchiveExamineesWarning clientId={client.id} />}
      </Modal>
    </form>
  )
}

/** Сколько сотрудников заблокирует архивация (решение 67): берётся `total` активных. */
function ArchiveExamineesWarning({ clientId }: { clientId: number }) {
  const { t } = useI18n()
  const active = useQuery({
    queryKey: ['examinees', clientId, 'activeCount'],
    queryFn: () =>
      unwrap(
        api.GET('/clients/{clientId}/examinees', {
          params: { path: { clientId }, query: { is_active: true, limit: 1 } },
        }),
      ),
    staleTime: 0,
  })
  if (active.isLoading) return <Loading label={t('common.loading')} />
  if (active.isError || !active.data) return <p>{t('client.archiveExamineesUnknown')}</p>
  if (active.data.total === 0) return null
  return <p>{t('client.archiveExaminees', { count: active.data.total })}</p>
}

/** Удаление клиента без связей (FR-CL-3). */
function ClientActions({ client }: { client: Client }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/clients/{clientId}', { params: { path: { clientId: client.id } } })),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: ['clients', client.id] })
      await qc.invalidateQueries({ queryKey: ['clients'] })
      toast.success(t('client.deleted'))
      navigate('/clients')
    },
    onError: (err: unknown) => toast.error(errorText(err, tryT)),
  })

  return (
    <div className="fs-section">
      <p className="ui-muted">{t('client.deleteHint')}</p>
      <ConfirmButton question={t('client.deleteConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
        {t('client.delete')}
      </ConfirmButton>
    </div>
  )
}
