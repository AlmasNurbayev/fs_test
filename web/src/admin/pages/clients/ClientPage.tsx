import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { Link, useLocation } from 'wouter'

import { api, can, isApiError, unwrap, type Client } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { clientSchema, type ClientForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { toast } from '../../ui/toast'
import { ClientFields } from './ClientFields'
import { CLIENT_FIELDS, clientBody, clientToForm } from './clientForm'

/** Карточка клиента: правка, архивация и удаление (FR-CL-1, FR-CL-3). Методист — только просмотр. */
export default function ClientPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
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
  return (
    <>
      <Card title={t('client.editTitle', { name: c.name })} extra={back}>
        <p className="ui-muted">
          {t('client.createdAt', { at: formatDateTime(c.created_at) })} ·{' '}
          {c.is_active ? <Tag tone="success">{t('clients.active')}</Tag> : <Tag>{t('clients.archived')}</Tag>}
        </p>
        {manage ? <EditClientForm key={c.updated_at} client={c} /> : <ClientDetails client={c} />}
      </Card>
      {manage && <ClientActions client={c} />}
    </>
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
          body: { ...clientBody(v), is_active: client.is_active },
        }),
      ),
    onSuccess: async (c) => {
      qc.setQueryData(['clients', client.id], c)
      await qc.invalidateQueries({ queryKey: ['clients'] })
      toast.success(t('common.saved'))
    },
    onError: (err) => {
      applyServerErrors(err, setError, CLIENT_FIELDS, tryT)
      if (isApiError(err, 'already_exists')) setError('code', { type: 'server', message: t('error.already_exists') })
    },
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed') && !isApiError(save.error, 'already_exists')

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <ClientFields control={control} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

/** Архивация, возврат из архива и удаление клиента без связей (FR-CL-3). */
function ClientActions({ client }: { client: Client }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const onError = (err: unknown) => toast.error(errorText(err, tryT))

  const setActive = useMutation({
    mutationFn: (active: boolean) =>
      unwrap(
        api.PUT('/clients/{clientId}', {
          params: { path: { clientId: client.id } },
          body: { ...clientBody(clientToForm(client)), is_active: active },
        }),
      ),
    onSuccess: async (c) => {
      qc.setQueryData(['clients', client.id], c)
      await qc.invalidateQueries({ queryKey: ['clients'] })
      toast.success(c.is_active ? t('client.restored') : t('client.archived'))
    },
    onError,
  })
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/clients/{clientId}', { params: { path: { clientId: client.id } } })),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: ['clients', client.id] })
      await qc.invalidateQueries({ queryKey: ['clients'] })
      toast.success(t('client.deleted'))
      navigate('/clients')
    },
    onError,
  })

  return (
    <Card>
      <div className="fs-actions">
        {client.is_active ? (
          <ConfirmButton question={t('client.archiveConfirm')} onConfirm={() => setActive.mutate(false)} loading={setActive.isPending}>
            {t('client.archive')}
          </ConfirmButton>
        ) : (
          <Button onPress={() => setActive.mutate(true)} loading={setActive.isPending}>
            {t('client.restore')}
          </Button>
        )}
        <ConfirmButton question={t('client.deleteConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
          {t('client.delete')}
        </ConfirmButton>
      </div>
    </Card>
  )
}
