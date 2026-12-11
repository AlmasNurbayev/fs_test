import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useController, useForm, useWatch } from 'react-hook-form'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { Link, useLocation, useSearch } from 'wouter'

import { api, isApiError, unwrap, type AssignmentCreated, type Test } from '@shared/api'
import { useMe } from '@shared/session'
import { errorText, fieldText } from '@shared/i18n/errors'
import { assignmentSchema, type AssignmentForm } from '@shared/schemas'

import { ClientRef, ProjectRef } from '../../components/OwnerLinks'
import { downloadCsv } from '../../csv'
import { RadioGroupField, TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result } from '../../ui/Card'
import { CopyButton } from '../../ui/CopyButton'
import { NativeSelectInput, Select } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { NotFoundPage } from '../NotFoundPage'
import { canAssign } from '../tests/testForm'
import { assignmentsHref, linksCsv, linksText, timeZones, withLinks } from './assignmentUtils'
import { ExamineeChooser } from './ExamineeChooser'

const FIELDS = ['ends_at', 'time_zone', 'starts_at', 'access_method', 'max_attempts', 'training_group', 'comment'] as const

/** Новое назначение тестирования `?test=ID`; без него — сначала выбор тестирования. */
export default function AssignPage() {
  const { t, tryT } = useI18n()
  const param = new URLSearchParams(useSearch()).get('test')
  const testId = Number(param)
  const valid = Number.isInteger(testId) && testId > 0
  const test = useQuery({
    queryKey: ['tests', testId],
    queryFn: () => unwrap(api.GET('/tests/{testId}', { params: { path: { testId } } })),
    enabled: valid,
  })

  if (param === null) return <TestChooser />
  if (!valid) return <NotFoundPage />
  if (test.isLoading) return <Loading label={t('common.loading')} />
  if (test.isError || !test.data) return <Result title={errorText(test.error, tryT)} />
  return <Assign key={testId} test={test.data} />
}

function TestChooser() {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [, navigate] = useLocation()
  const tests = useQuery({
    queryKey: ['tests', 'list', 'assignable'],
    queryFn: () => unwrap(api.GET('/tests', { params: { query: { status: 'current', sort: '-updated_at', limit: 200 } } })),
  })
  if (tests.isPending) return <Loading label={t('common.loading')} />
  // Черновик назначается с публикацией — только с правом на тестирования (решение 127).
  const items = (tests.data?.items ?? []).filter((x) => canAssign(x, me))
  return (
    <Card title={t('assign.title')}>
      {tests.isError && <Alert tone="error" title={errorText(tests.error, tryT)} />}
      {tests.isSuccess && items.length === 0 ? (
        <p>
          {t('assign.noTests')}{' '}
          <Link href="/tests" className="ui-link">
            {t('nav.tests')}
          </Link>
        </p>
      ) : (
        <div className="fs-narrow-form">
          <Select
            label={t('assignments.col.test')}
            value={undefined}
            onChange={(id) => id && navigate(`/assignments/new?test=${id}`, { replace: true })}
            options={items.map((x) => ({
              value: String(x.id),
              label: `${x.client_name}: ${x.name ?? x.name_kk}` + (x.status === 'draft' ? ` (${t('test.status.draft').toLowerCase()})` : ''),
            }))}
          />
        </div>
      )}
    </Card>
  )
}

function Assign({ test: x }: { test: Test }) {
  const { t, tryT } = useI18n()
  const form = useQuery({
    queryKey: ['assignments', 'form', x.id],
    queryFn: () => unwrap(api.GET('/tests/{testId}/assignment-form', { params: { path: { testId: x.id } } })),
    // Значения по умолчанию берутся один раз: обновление не должно стирать введённое.
    staleTime: Infinity,
    gcTime: 0,
  })
  const [done, setDone] = useState<AssignmentCreated | null>(null)
  const assignable = canAssign(x, useMe().data)

  return (
    <Card
      title={t('assign.title')}
      extra={
        <Link href={assignmentsHref({ test: x.id })} className="ui-link">
          {t('assign.toList')}
        </Link>
      }
    >
      <p className="ui-muted">
        <ClientRef id={x.client_id} name={x.client_name} /> · <ProjectRef id={x.project_id} name={x.project_name} /> ·{' '}
        <Link href={`/tests/${x.id}`} className="ui-link">
          {x.name ?? x.name_kk}
        </Link>
      </p>
      {done ? (
        <Done result={done} onMore={() => setDone(null)} testId={x.id} />
      ) : !assignable ? (
        <Alert tone="warning" title={t(x.project_active ? 'error.test_not_published' : 'error.project_archived')} />
      ) : form.isError ? (
        <Alert tone="error" title={errorText(form.error, tryT)} />
      ) : !form.data ? (
        <Loading label={t('common.loading')} />
      ) : (
        <AssignForm
          testId={x.id}
          data={form.data}
          onDone={setDone}
          lockName={x.first_assigned_at === null ? (x.name ?? x.name_kk ?? '') : undefined}
          draft={x.status === 'draft'}
        />
      )}
    </Card>
  )
}

type FormData = {
  time_zone: string
  max_attempts: number
  training_groups: string[]
  examinees: Parameters<typeof ExamineeChooser>[0]['examinees']
}

/**
 * Форма назначения. lockName — тестирование ещё не назначалось: перед записью первого
 * назначения спрашиваем, ведь после него тестирование не меняется (FR-T-14). draft — черновик:
 * он опубликуется вместе с назначением (решение 127), о чём и предупреждаем.
 */
function AssignForm({ testId, data, onDone, lockName, draft = false }: {
  testId: number
  data: FormData
  onDone: (r: AssignmentCreated) => void
  lockName?: string
  draft?: boolean
}) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const groupsId = useId()
  const [selected, setSelected] = useState<number[]>([])
  const [nobody, setNobody] = useState(false)
  // Значения формы, ждущие подтверждения блокировки тестирования.
  const [pending, setPending] = useState<AssignmentForm | null>(null)
  const { control, handleSubmit, setError } = useForm<AssignmentForm>({
    resolver: zodResolver(assignmentSchema),
    defaultValues: {
      ends_at: '',
      time_zone: data.time_zone,
      starts_at: '',
      access_method: 'link',
      max_attempts: String(data.max_attempts),
      training_group: '',
      comment: '',
    },
  })
  const method = useWatch({ control, name: 'access_method' })
  const zone = useController({ control, name: 'time_zone' })

  const save = useMutation({
    mutationFn: (v: AssignmentForm) =>
      unwrap(
        api.POST('/assignments', {
          body: {
            test_id: testId,
            examinee_ids: selected,
            ends_at: v.ends_at,
            starts_at: v.starts_at || null,
            time_zone: v.time_zone,
            access_method: v.access_method,
            max_attempts: v.access_method === 'link' ? null : Number(v.max_attempts),
            training_group: v.training_group || null,
            comment: v.comment || null,
            publish: draft,
          },
        }),
      ),
    onSuccess: async (result) => {
      await Promise.all([qc.invalidateQueries({ queryKey: ['assignments', 'list'] }), qc.invalidateQueries({ queryKey: ['tests'] })])
      onDone(result)
    },
    onError: (err) => applyServerErrors(err, setError, FIELDS, tryT),
  })
  const peopleError = isApiError(save.error, 'validation_failed') ? save.error.fields.examinee_ids : undefined
  const otherError = save.isError && !isApiError(save.error, 'validation_failed') ? errorText(save.error, tryT) : undefined

  return (
    <form
      noValidate
      onSubmit={handleSubmit((v) => {
        setNobody(selected.length === 0)
        if (selected.length === 0) return
        if (lockName !== undefined) setPending(v)
        else save.mutate(v)
      })}
    >
      <Modal
        isOpen={pending !== null}
        onClose={() => setPending(null)}
        title={t(draft ? 'assign.publishTitle' : 'assign.lockTitle')}
        footer={
          <>
            <Button onPress={() => setPending(null)}>{t('common.no')}</Button>
            <Button
              variant="primary"
              onPress={() => {
                if (pending) save.mutate(pending)
                setPending(null)
              }}
            >
              {t('common.yes')}
            </Button>
          </>
        }
      >
        <p>{t(draft ? 'assign.publishText' : 'assign.lockText', { name: lockName ?? '' })}</p>
        <p>{t('assign.lockQuestion')}</p>
      </Modal>
      {draft && <Alert tone="warning" title={t('assign.draftHint')} />}
      <h3 className="fs-subtitle">{t('assign.people')}</h3>
      <ExamineeChooser examinees={data.examinees} selected={selected} onChange={setSelected} />
      {nobody && selected.length === 0 && <p className="ui-field__error">{t('assign.choose')}</p>}
      {peopleError && <p className="ui-field__error">{fieldText(peopleError, tryT)}</p>}

      <h3 className="fs-subtitle">{t('assign.terms')}</h3>
      <div className="fs-assign-terms">
        <TextField control={control} name="ends_at" type="datetime-local" label={t('assign.endsAt')} hint={t('assign.endsAtHint')} required />
        <NativeSelectInput
          label={t('assign.timeZone')}
          value={zone.field.value}
          onChange={zone.field.onChange}
          options={timeZones(data.time_zone)}
          error={zone.fieldState.error?.message}
          required
        />
        <TextField control={control} name="starts_at" type="datetime-local" label={t('assign.startsAt')} hint={t('assign.startsAtHint')} />
      </div>
      <RadioGroupField
        control={control}
        name="access_method"
        label={t('assign.access')}
        options={[
          { value: 'link', label: t('assign.byLink') },
          { value: 'password', label: t('assign.byPassword') },
        ]}
        required
      />
      <div className="fs-assign-terms">
        {method === 'link' ? (
          <p className="ui-muted">{t('assign.linkAttempts')}</p>
        ) : (
          <TextField control={control} name="max_attempts" label={t('test.maxAttempts')} required />
        )}
        <TextField control={control} name="training_group" label={t('assign.group')} list={groupsId} autoComplete="off" />
        <datalist id={groupsId}>
          {data.training_groups.map((g) => (
            <option key={g} value={g}>
              {g}
            </option>
          ))}
        </datalist>
      </div>
      <TextAreaField control={control} name="comment" label={t('assign.comment')} rows={2} />
      {otherError && <Alert tone="error" title={otherError} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('assign.submit', { n: selected.length })}
      </Button>
    </form>
  )
}

/** Итог: кому назначено, кому нет и ссылки для рассылки. */
function Done({ result, testId, onMore }: { result: AssignmentCreated; testId: number; onMore: () => void }) {
  const { t } = useI18n()
  const links = withLinks(result.created)
  const header = [t('assignments.col.person'), t('user.login'), t('assign.group'), t('assign.endsAt'), t('assignments.col.link')]
  return (
    <>
      <Alert tone={result.created.length > 0 ? 'success' : 'warning'} title={t('assign.done', { n: result.created.length })} />
      {result.skipped.length > 0 && (
        <Alert tone="warning" title={t('assign.skipped', { n: result.skipped.length })}>
          <ul className="fs-answers">
            {result.skipped.map((s) => (
              <li key={s.examinee_id}>
                {s.full_name} — {t(`assign.reason.${s.reason}`)}
              </li>
            ))}
          </ul>
        </Alert>
      )}
      {links.length > 0 && (
        <>
          <p className="ui-muted">{t('assign.linksHint')}</p>
          <div className="fs-row-actions">
            <CopyButton text={linksText(links)} />
            <Button size="sm" onPress={() => downloadCsv('links.csv', linksCsv(header, links))}>
              {t('assignments.csv')}
            </Button>
          </div>
          <div className="ui-table-wrap">
            <Table aria-label={t('assignments.col.link')} className="ui-table">
              <TableHeader>
                <Column id="name" isRowHeader>
                  {t('assignments.col.person')}
                </Column>
                <Column id="link">{t('assignments.col.link')}</Column>
                <Column id="copy">{t('common.actions')}</Column>
              </TableHeader>
              <TableBody items={links}>
                {(a) => (
                  <Row id={a.id}>
                    <Cell>{a.full_name}</Cell>
                    <Cell>
                      <span className="fs-link-text">{a.link?.url}</span>
                    </Cell>
                    <Cell>
                      <CopyButton text={a.link?.url ?? ''} />
                    </Cell>
                  </Row>
                )}
              </TableBody>
            </Table>
          </div>
        </>
      )}
      <div className="fs-row-actions fs-assign-next">
        <Link href={assignmentsHref({ test: testId })} className="ui-link">
          {t('assign.toList')}
        </Link>
        <Button size="sm" onPress={onMore}>
          {t('assign.more')}
        </Button>
      </div>
    </>
  )
}
