import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'

import { api, ApiError, isApiError, unwrap, type ExamineeDuplicates } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { examineeGenerateSchema, parsePeople, textOrNull, type ExamineeGenerateForm, type PersonLine } from '@shared/schemas'

import { downloadCsv, toCsv } from '../../csv'
import { TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { CopyButton } from '../../ui/CopyButton'
import { SwitchInput } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'

type Created = { full_name: string; login: string; password: string }
type DupRow = ExamineeDuplicates['rows'][number]
type Person = PersonLine & { allow_name_match: boolean }

/**
 * Совпадения последней отправки: строки списка и что с ними не так (решение 70).
 * text — текст списка, к которому относится разбор: после правки списка разбор не действует.
 */
type Review = { text: string; people: Person[]; rows: DupRow[] }

function duplicatesOf(err: unknown): DupRow[] | null {
  if (!(err instanceof ApiError) || err.code !== 'examinee_duplicates') return null
  const d = err.details as ExamineeDuplicates | undefined
  return d?.rows ?? null
}

/**
 * Список людей → сотрудники с логинами и паролями; пароли видны только здесь, один раз (FR-CL-7).
 * Повторная загрузка (решение 70): занятый или повторяющийся табельный номер блокирует строку,
 * совпадение ФИО — строка пропускается, если пользователь не отметил «всё равно создать».
 */
export function GenerateModal({ clientId, onClose }: { clientId: number; onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [created, setCreated] = useState<Created[] | null>(null)
  const [lastReview, setReview] = useState<Review | null>(null)
  // Строки с совпадением ФИО, которые пользователь решил создать (индексы в review.people).
  const [allowed, setAllowed] = useState<ReadonlySet<number>>(new Set())
  // Текст списка, для которого после отметок не осталось строк.
  const [nothingFor, setNothingFor] = useState<string | null>(null)
  const { control, handleSubmit, setError } = useForm<ExamineeGenerateForm>({
    resolver: zodResolver(examineeGenerateSchema),
    defaultValues: { people: '', position: '', department: '' },
  })
  // Правка списка отменяет разбор совпадений: проверять заново будет сервер.
  const text = useWatch({ control, name: 'people' })
  const review = lastReview?.text === text ? lastReview : null
  const nothingLeft = nothingFor === text

  const generate = useMutation({
    mutationFn: ({ body }: { body: { people: Person[]; position: string | null; department: string | null }; text: string }) =>
      unwrap(api.POST('/clients/{clientId}/examinees/generate', { params: { path: { clientId } }, body })),
    onSuccess: async (r) => {
      setCreated(r.items.map((i) => ({ full_name: i.examinee.full_name, login: i.examinee.login, password: i.password })))
      await qc.invalidateQueries({ queryKey: ['examinees', clientId] })
    },
    onError: (err, { body, text: sent }) => {
      const rows = duplicatesOf(err)
      if (rows) {
        setReview({ text: sent, people: body.people, rows })
        setAllowed(new Set())
        return
      }
      applyServerErrors(err, setError, ['position', 'department'], tryT)
      if (isApiError(err, 'validation_failed') && err.fields.people) {
        setError('people', { type: 'server', message: tryT(`field.${err.fields.people}`) ?? t('field.invalid') })
      }
    },
  })

  const submit = (v: ExamineeGenerateForm) => {
    const common = { position: textOrNull(v.position), department: textOrNull(v.department) }
    if (!review) {
      generate.mutate({ body: { people: parsePeople(v.people).map((p) => ({ ...p, allow_name_match: false })), ...common }, text: v.people })
      return
    }
    // Повтор после разбора: строки с совпадением ФИО без отметки пропускаются.
    const soft = new Set(review.rows.filter((r) => !r.hard).map((r) => r.row))
    const people = review.people.flatMap((p, i) => {
      if (!soft.has(i)) return [p]
      return allowed.has(i) ? [{ ...p, allow_name_match: true }] : []
    })
    if (people.length === 0) {
      setNothingFor(v.people)
      return
    }
    generate.mutate({ body: { people, ...common }, text: v.people })
  }

  const hasHard = review?.rows.some((r) => r.hard) ?? false
  const showAlert =
    generate.isError && !isApiError(generate.error, 'validation_failed') && !duplicatesOf(generate.error)
  const asText = (rows: Created[]) => rows.map((r) => `${r.full_name}\t${r.login}\t${r.password}`).join('\n')

  return (
    <Modal
      isOpen
      title={t('examinees.add')}
      onClose={onClose}
      footer={
        created ? (
          <Button variant="primary" onPress={onClose}>
            {t('common.close')}
          </Button>
        ) : (
          <>
            <Button onPress={onClose}>{t('common.cancel')}</Button>
            <Button
              variant="primary"
              type="submit"
              form="generate-examinees"
              loading={generate.isPending}
              isDisabled={hasHard}
            >
              {review ? t('examinees.dupSubmit') : t('common.create')}
            </Button>
          </>
        )
      }
    >
      {created ? (
        <>
          <Alert tone="warning" title={t('examinees.passwordsOnce')} />
          <div className="ui-table-wrap">
            <table className="ui-table">
              <thead>
                <tr>
                  <th>{t('examinee.fullName')}</th>
                  <th>{t('examinee.login')}</th>
                  <th>{t('examinee.password')}</th>
                </tr>
              </thead>
              <tbody>
                {created.map((r) => (
                  <tr key={r.login}>
                    <td>{r.full_name}</td>
                    <td>{r.login}</td>
                    <td className="fs-mono">{r.password}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="fs-row-actions">
            <CopyButton text={asText(created)} />
            {/* Файл собирается в браузере из уже показанных паролей: на сервер они больше не уходят (FR-CL-7, решение 121). */}
            <Button
              size="sm"
              onPress={() =>
                downloadCsv(
                  'passwords.csv',
                  toCsv(
                    [t('examinee.fullName'), t('examinee.login'), t('examinee.password')],
                    created.map((r) => [r.full_name, r.login, r.password]),
                  ),
                )
              }
            >
              {t('examinees.passwordsCsv')}
            </Button>
          </div>
        </>
      ) : (
        <form id="generate-examinees" noValidate onSubmit={handleSubmit(submit)}>
          <TextAreaField control={control} name="people" label={t('examinees.fullNames')} hint={t('examinees.fullNamesHint')} required />
          <TextField control={control} name="position" label={t('examinee.position')} hint={t('examinees.commonHint')} autoComplete="off" />
          <TextField control={control} name="department" label={t('examinee.department')} hint={t('examinees.commonHint')} autoComplete="off" />
          {review && (
            <DuplicatesReview
              review={review}
              allowed={allowed}
              onToggle={(i, on) => {
                setNothingFor(null)
                setAllowed((cur) => {
                  const next = new Set(cur)
                  if (on) next.add(i)
                  else next.delete(i)
                  return next
                })
              }}
            />
          )}
          {nothingLeft && <Alert tone="info" title={t('examinees.dupNothing')} />}
          {showAlert && <Alert tone="error" title={errorText(generate.error, tryT)} />}
        </form>
      )}
    </Modal>
  )
}

/** Таблица совпадений: жёсткие — исправить список, мягкие (ФИО) — отметить, если это тёзка. */
function DuplicatesReview({ review, allowed, onToggle }: {
  review: Review
  allowed: ReadonlySet<number>
  onToggle: (row: number, on: boolean) => void
}) {
  const { t } = useI18n()
  const hardRows = new Set(review.rows.filter((r) => r.hard).map((r) => r.row))
  const hasHard = hardRows.size > 0
  const who = (r: DupRow) => {
    const x = r.examinee
    if (!x) return ''
    const no = x.personnel_no ? `, ${t('examinee.personnelNoShort')} ${x.personnel_no}` : ''
    const blocked = x.is_active ? '' : `, ${t('examinees.dupBlocked')}`
    return `${x.full_name} (${x.login}${no}${blocked})`
  }
  // В одной строке может быть и совпадение номера, и ФИО — выводим все, переключатель — один раз.
  const shown = new Set<number>()
  return (
    <>
      <Alert tone={hasHard ? 'error' : 'warning'} title={t('examinees.dupTitle')}>
        <p>{hasHard ? t('examinees.dupHardHint') : t('examinees.dupSoftHint')}</p>
      </Alert>
      <div className="ui-table-wrap">
        <table className="ui-table">
          <thead>
            <tr>
              <th>{t('examinees.dupRow')}</th>
              <th>{t('examinees.dupPerson')}</th>
              <th>{t('examinees.dupMatch')}</th>
              <th>{t('examinees.dupAction')}</th>
            </tr>
          </thead>
          <tbody>
            {review.rows.map((r) => {
              const p = review.people[r.row]
              const first = !shown.has(r.row)
              shown.add(r.row)
              return (
                <tr key={`${r.row}-${r.reason}`}>
                  <td>{r.row + 1}</td>
                  <td>
                    {p?.full_name}
                    {p?.personnel_no && ` (${t('examinee.personnelNoShort')} ${p.personnel_no})`}
                  </td>
                  <td>{t(`examinees.dup.${r.reason}`, { who: who(r), row: (r.same_as_row ?? 0) + 1 })}</td>
                  <td>
                    {hardRows.has(r.row) ? (
                      first && <span className="ui-field__error">{t('examinees.dupFix')}</span>
                    ) : (
                      first && (
                        <SwitchInput
                          label={t('examinees.dupCreate')}
                          value={allowed.has(r.row)}
                          onChange={(on) => onToggle(r.row, on)}
                        />
                      )
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </>
  )
}
