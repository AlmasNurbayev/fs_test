import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link } from 'wouter'

import { api, can, isApiError, unwrap, type ExamineeCard } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDate, formatDateTime } from '@shared/format'
import { emailOrNull, examineeSchema, jobSchema, textOrNull, type ExamineeForm, type JobForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { OneTimePassword } from '../../components/OneTimePassword'
import { UserSessionsCard } from '../../components/UserSessionsCard'
import { SwitchField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { toast } from '../../ui/toast'

const key = (id: number) => ['examinees', 'card', id]

/** Карточка сотрудника клиента: данные, блокировка, история должностей, пароль (FR-CL-4, FR-CL-8). */
export default function ExamineePage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const card = useQuery({
    queryKey: key(id),
    queryFn: () => unwrap(api.GET('/examinees/{examineeId}', { params: { path: { examineeId: id } } })),
  })
  if (card.isLoading) return <Loading label={t('common.loading')} />
  if (card.isError || !card.data) return <Result title={errorText(card.error, tryT)} />
  const x = card.data.examinee
  return (
    <>
      <Card
        title={t('examinee.title', { name: x.full_name })}
        extra={
          <Link href={`/examinees?client=${x.client_id}`} className="ui-link">
            {t('examinee.toList')}
          </Link>
        }
      >
        <p className="ui-muted">
          {t('examinee.login')}: <b>{x.login}</b> · {t('user.lastLogin', { at: formatDateTime(x.last_login_at) })}
          {can(me, 'reports.personal') && (
            <>
              {' · '}
              <Link href={`/results?examinee=${x.id}`} className="ui-link">
                {t('examinee.results')}
              </Link>
              {' · '}
              <Link href={`/reports/examinees/${x.id}`} className="ui-link">
                {t('report.personal')}
              </Link>
            </>
          )}
        </p>
        <EditForm key={x.updated_at} card={card.data} />
      </Card>
      <JobCard card={card.data} />
      <PasswordCard id={x.id} userId={x.user_id} />
      <UserSessionsCard userId={x.user_id} />
    </>
  )
}

function EditForm({ card }: { card: ExamineeCard }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const x = card.examinee
  const { control, handleSubmit, setError } = useForm<ExamineeForm>({
    resolver: zodResolver(examineeSchema),
    defaultValues: { full_name: x.full_name, email: x.email ?? '', personnel_no: x.personnel_no ?? '', is_active: x.is_active },
  })
  const save = useMutation({
    mutationFn: (v: ExamineeForm) =>
      unwrap(
        api.PUT('/examinees/{examineeId}', {
          params: { path: { examineeId: x.id } },
          body: { full_name: v.full_name, email: emailOrNull(v.email), personnel_no: textOrNull(v.personnel_no), is_active: v.is_active },
        }),
      ),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['examinees'] })
      // Блокировка завершает сессии (FR-AU-7).
      await qc.invalidateQueries({ queryKey: ['users', x.user_id, 'sessions'] })
      toast.success(t('common.saved'))
    },
    onError: (err) => applyServerErrors(err, setError, ['full_name', 'email', 'personnel_no'], tryT),
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')
  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <TextField control={control} name="full_name" label={t('examinee.fullName')} autoComplete="off" required />
      <TextField control={control} name="email" type="email" label={t('user.email')} autoComplete="off" />
      <TextField control={control} name="personnel_no" label={t('examinee.personnelNo')} autoComplete="off" />
      <SwitchField control={control} name="is_active" label={t('users.active')} hint={t('examinee.activeHint')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

/** Текущие должность и подразделение, новая запись и история (FR-CL-8). */
function JobCard({ card }: { card: ExamineeCard }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const x = card.examinee
  const { control, handleSubmit, setError, reset } = useForm<JobForm>({
    resolver: zodResolver(jobSchema),
    defaultValues: { position: '', department: '', valid_from: '' },
  })
  const add = useMutation({
    mutationFn: (v: JobForm) =>
      unwrap(
        api.POST('/examinees/{examineeId}/job-history', {
          params: { path: { examineeId: x.id } },
          body: { position: textOrNull(v.position), department: textOrNull(v.department), ...(v.valid_from ? { valid_from: v.valid_from } : {}) },
        }),
      ),
    onSuccess: async (c) => {
      qc.setQueryData(key(x.id), c)
      await qc.invalidateQueries({ queryKey: ['examinees'] })
      reset()
      toast.success(t('common.saved'))
    },
    onError: (err) => applyServerErrors(err, setError, ['position', 'department', 'valid_from'], tryT),
  })
  return (
    <Card title={t('examinee.job')}>
      <p>
        {t('examinee.position')}: <b>{x.position ?? '—'}</b> · {t('examinee.department')}: <b>{x.department ?? '—'}</b>
      </p>
      <form noValidate onSubmit={handleSubmit((v) => add.mutate(v))} className="fs-narrow-form">
        <TextField control={control} name="position" label={t('examinee.position')} autoComplete="off" />
        <TextField control={control} name="department" label={t('examinee.department')} autoComplete="off" />
        <TextField control={control} name="valid_from" type="date" label={t('examinee.validFrom')} hint={t('examinee.validFromHint')} />
        <Button type="submit" loading={add.isPending}>
          {t('examinee.addJob')}
        </Button>
      </form>
      {card.history.length > 0 && (
        <div className="ui-table-wrap">
          <table className="ui-table">
            <caption className="visually-hidden">{t('examinee.history')}</caption>
            <thead>
              <tr>
                <th>{t('examinee.validFrom')}</th>
                <th>{t('examinee.position')}</th>
                <th>{t('examinee.department')}</th>
                <th>{t('examinee.createdBy')}</th>
              </tr>
            </thead>
            <tbody>
              {card.history.map((h) => (
                <tr key={h.id}>
                  <td>{formatDate(h.valid_from)}</td>
                  <td>{h.position ?? '—'}</td>
                  <td>{h.department ?? '—'}</td>
                  <td>
                    {h.created_by ?? '—'}, {formatDateTime(h.created_at)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  )
}

function PasswordCard({ id, userId }: { id: number; userId: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [generated, setGenerated] = useState<string | null>(null)
  const reset = useMutation({
    mutationFn: () => unwrap(api.PUT('/examinees/{examineeId}/password', { params: { path: { examineeId: id } } })),
    onSuccess: async (r) => {
      setGenerated(r.generated_password ?? null)
      await qc.invalidateQueries({ queryKey: ['users', userId, 'sessions'] })
    },
    onError: (err) => toast.error(errorText(err, tryT)),
  })
  return (
    <Card title={t('user.password')}>
      {generated ? (
        <OneTimePassword password={generated} hint={t('examinee.oneTimePasswordHint')} />
      ) : (
        <ConfirmButton question={t('examinee.resetConfirm')} onConfirm={() => reset.mutate()} loading={reset.isPending}>
          {t('examinee.resetPassword')}
        </ConfirmButton>
      )}
    </Card>
  )
}
