import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useForm } from 'react-hook-form'
import { Link, useLocation } from 'wouter'

import { api, can, isApiError, unwrap, type Software, type SoftwareVersion } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { softwareSchema, versionSchema, type SoftwareForm, type VersionForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { SwitchField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { toast } from '../../ui/toast'
import { SoftwareFields } from './SoftwareFields'
import { SOFTWARE_FIELDS, softwareToForm } from './softwareForm'

type CardData = { software: Software; versions: SoftwareVersion[] }

/** Карточка ПО и его версии (FR-PT-7, решение 71). */
export default function SoftwarePage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const card = useQuery({
    queryKey: ['software', id],
    queryFn: () => unwrap(api.GET('/software/{softwareId}', { params: { path: { softwareId: id } } })),
  })
  const back = (
    <Link href="/software" className="ui-link">
      {t('common.back')}
    </Link>
  )

  if (card.isLoading) return <Loading label={t('common.loading')} />
  if (card.isError || !card.data) return <Result title={errorText(card.error, tryT)} actions={back} />
  const { software: s, versions } = card.data
  const manage = can(me, 'catalog.manage')
  return (
    <>
      <Card title={t('software.editTitle', { name: s.name })} extra={back}>
        <p className="ui-muted">
          {t('software.createdAt', { at: formatDateTime(s.created_at) })} ·{' '}
          {s.is_active ? <Tag tone="success">{t('software.active')}</Tag> : <Tag>{t('software.archived')}</Tag>}
        </p>
        {manage ? (
          <EditSoftwareForm key={s.updated_at} software={s} />
        ) : (
          <dl className="fs-details">
            <div>
              <dt>{t('software.shortName')}</dt>
              <dd>{s.short_name}</dd>
            </div>
          </dl>
        )}
      </Card>
      <VersionsCard software={s} versions={versions} manage={manage} />
      {manage && <DeleteSoftwareCard software={s} />}
    </>
  )
}

function EditSoftwareForm({ software }: { software: Software }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<SoftwareForm>({
    resolver: zodResolver(softwareSchema),
    defaultValues: softwareToForm(software),
  })
  useEffect(() => reset(softwareToForm(software)), [software, reset])

  const save = useMutation({
    mutationFn: (v: SoftwareForm) =>
      unwrap(api.PUT('/software/{softwareId}', { params: { path: { softwareId: software.id } }, body: v })),
    onSuccess: async (s) => {
      qc.setQueryData<CardData>(['software', software.id], (old) => old && { ...old, software: s })
      await qc.invalidateQueries({ queryKey: ['software'] })
      if (s.is_active === software.is_active) toast.success(t('common.saved'))
      else toast.success(s.is_active ? t('software.restored') : t('software.archivedDone'))
    },
    onError: (err) => {
      applyServerErrors(err, setError, SOFTWARE_FIELDS, tryT)
      if (isApiError(err, 'already_exists')) setError('name', { type: 'server', message: t('software.taken') })
    },
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed') && !isApiError(save.error, 'already_exists')

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <SoftwareFields control={control} />
      <SwitchField control={control} name="is_active" label={t('software.activeLabel')} hint={t('software.activeHint')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

/** Версии по возрастанию номера; номера не меняются — только архив или удаление неиспользованной. */
function VersionsCard({ software, versions, manage }: { software: Software; versions: SoftwareVersion[]; manage: boolean }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const refresh = () => qc.invalidateQueries({ queryKey: ['software'] })
  const onError = (err: unknown) => toast.error(errorText(err, tryT))
  const toggle = useMutation({
    mutationFn: (v: SoftwareVersion) =>
      unwrap(api.PUT('/software-versions/{versionId}', { params: { path: { versionId: v.id } }, body: { is_active: !v.is_active } })),
    onSuccess: refresh,
    onError,
  })
  const remove = useMutation({
    mutationFn: (v: SoftwareVersion) => unwrap(api.DELETE('/software-versions/{versionId}', { params: { path: { versionId: v.id } } })),
    onSuccess: async () => {
      await refresh()
      toast.success(t('version.deleted'))
    },
    onError,
  })

  return (
    <Card title={t('version.title')}>
      <p className="ui-muted">{t('version.hint')}</p>
      <div className="ui-table-wrap">
        <Table aria-label={t('version.title')} className="ui-table">
          <TableHeader>
            <Column id="label" isRowHeader>
              {t('version.label')}
            </Column>
            <Column id="status">{t('clients.col.status')}</Column>
            <Column id="created_at">{t('clients.col.created')}</Column>
            {manage && <Column id="actions">{t('common.actions')}</Column>}
          </TableHeader>
          <TableBody items={versions} renderEmptyState={() => <div className="ui-table__empty">{t('version.empty')}</div>}>
            {(v) => (
              <Row id={v.id}>
                <Cell>{v.label}</Cell>
                <Cell>{v.is_active ? <Tag tone="success">{t('software.active')}</Tag> : <Tag>{t('software.archived')}</Tag>}</Cell>
                <Cell>{formatDateTime(v.created_at)}</Cell>
                {manage && (
                  <Cell>
                    <span className="fs-row-actions">
                      <Button size="sm" onPress={() => toggle.mutate(v)} loading={toggle.isPending && toggle.variables?.id === v.id}>
                        {v.is_active ? t('version.archive') : t('version.restore')}
                      </Button>
                      <ConfirmButton
                        size="sm"
                        question={t('version.deleteConfirm', { label: v.label })}
                        onConfirm={() => remove.mutate(v)}
                        loading={remove.isPending && remove.variables?.id === v.id}
                      >
                        {t('version.delete')}
                      </ConfirmButton>
                    </span>
                  </Cell>
                )}
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      {manage && <AddVersionForm softwareId={software.id} />}
    </Card>
  )
}

const emptyVersion: VersionForm = { major: '', minor: '', release: '' }

function AddVersionForm({ softwareId }: { softwareId: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<VersionForm>({
    resolver: zodResolver(versionSchema),
    defaultValues: emptyVersion,
  })
  const add = useMutation({
    mutationFn: (v: VersionForm) =>
      unwrap(
        api.POST('/software/{softwareId}/versions', {
          params: { path: { softwareId } },
          body: { major: Number(v.major), minor: Number(v.minor), release: v.release === '' ? 0 : Number(v.release) },
        }),
      ),
    onSuccess: async (v) => {
      reset(emptyVersion)
      await qc.invalidateQueries({ queryKey: ['software'] })
      toast.success(t('version.added', { label: v.label }))
    },
    onError: (err) => {
      applyServerErrors(err, setError, ['major', 'minor', 'release'], tryT)
      if (isApiError(err, 'already_exists')) setError('major', { type: 'server', message: t('version.taken') })
    },
  })
  const showAlert = add.isError && !isApiError(add.error, 'validation_failed') && !isApiError(add.error, 'already_exists')

  return (
    <form noValidate onSubmit={handleSubmit((v) => add.mutate(v))}>
      <h3 className="fs-subtitle">{t('version.add')}</h3>
      <div className="fs-inline-fields">
        <TextField control={control} name="major" label={t('version.major')} autoComplete="off" required />
        <TextField control={control} name="minor" label={t('version.minor')} autoComplete="off" required />
        <TextField control={control} name="release" label={t('version.release')} hint={t('version.releaseHint')} autoComplete="off" />
      </div>
      {showAlert && <Alert tone="error" title={errorText(add.error, tryT)} />}
      <Button variant="primary" type="submit" loading={add.isPending}>
        {t('version.addButton')}
      </Button>
    </form>
  )
}

/** Удаление ПО без версий и ссылок; иначе — только архив. */
function DeleteSoftwareCard({ software }: { software: Software }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/software/{softwareId}', { params: { path: { softwareId: software.id } } })),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: ['software', software.id] })
      await qc.invalidateQueries({ queryKey: ['software'] })
      toast.success(t('software.deleted'))
      navigate('/software')
    },
    onError: (err: unknown) => toast.error(errorText(err, tryT)),
  })
  return (
    <Card>
      <p className="ui-muted">{t('software.deleteHint')}</p>
      <ConfirmButton question={t('software.deleteConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
        {t('software.delete')}
      </ConfirmButton>
    </Card>
  )
}
