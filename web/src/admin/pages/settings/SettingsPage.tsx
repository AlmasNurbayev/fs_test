import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { FileTrigger } from 'react-aria-components'
import { useForm } from 'react-hook-form'

import { api, isApiError, unwrap, type Schemas } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { organizerSchema, type OrganizerForm } from '@shared/schemas'

import { TextAreaField, TextField } from '../../form/fields'
import { TextInput } from '../../ui/inputs'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { toast } from '../../ui/toast'

type Organizer = Schemas['Organizer']

const KEY = ['settings', 'organizer']
const FIELDS = ['name', 'requisites'] as const
const LOGO_TYPES = ['image/png', 'image/jpeg']

/** Настройки системы; в MVP — реквизиты и логотип организатора (FR-RE-7), только администратор. */
export default function SettingsPage() {
  const { t, tryT } = useI18n()
  const org = useQuery({ queryKey: KEY, queryFn: () => unwrap(api.GET('/settings/organizer')) })

  if (org.isLoading) return <Loading label={t('common.loading')} />
  if (org.isError || !org.data) return <Result title={errorText(org.error, tryT)} />
  return (
    <Card title={`${t('settings.title')}: ${t('settings.organizer')}`}>
      <p className="ui-muted">{t('settings.organizerHint')}</p>
      <OrganizerFields organizer={org.data} />
      <Logo organizer={org.data} />
      <CertificateFormat />
      <section className="fs-settings-section">
        <h3>{t('settings.sample')}</h3>
        <p className="ui-muted">{t('settings.sampleHint')}</p>
        <a className="ui-button ui-button--secondary" href="/api/v1/settings/organizer/sample" download>
          {t('settings.sample')}
        </a>
      </section>
    </Card>
  )
}

const toForm = (o: Organizer): OrganizerForm => ({ name: o.name, requisites: o.requisites })

function OrganizerFields({ organizer }: { organizer: Organizer }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<OrganizerForm>({
    resolver: zodResolver(organizerSchema),
    defaultValues: toForm(organizer),
  })
  // Сбрасывать форму — только когда изменились сохранённые название и реквизиты: загрузка
  // логотипа возвращает те же значения, а несохранённый ввод терять нельзя.
  const { name, requisites } = organizer
  useEffect(() => reset({ name, requisites }), [name, requisites, reset])
  const save = useMutation({
    mutationFn: (v: OrganizerForm) => unwrap(api.PUT('/settings/organizer', { body: v })),
    onSuccess: (o) => {
      qc.setQueryData(KEY, o)
      toast.success(t('common.saved'))
    },
    onError: (err) => applyServerErrors(err, setError, FIELDS, tryT),
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')
  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <TextField control={control} name="name" label={t('settings.name')} autoComplete="organization" />
      <TextAreaField control={control} name="requisites" label={t('settings.requisites')} hint={t('settings.requisitesHint')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

/** Сообщение об отказе в логотипе: формат или пределы размера (как у картинок вопросов). */
function logoError(err: unknown, tryT: Parameters<typeof errorText>[1]): string {
  if (!isApiError(err, 'validation_failed') || !err.fields.file) return errorText(err, tryT)
  const max = err.detailNumber('max_bytes')
  const mb = max === undefined ? '' : String(Math.round((max / 1048576) * 10) / 10).replace('.', ',')
  return fieldText(err.fields.file, tryT, { mb, px: err.detailNumber('max_side') ?? '' })
}

function Logo({ organizer }: { organizer: Organizer }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const upload = useMutation({
    mutationFn: (file: File) => {
      const form = new FormData()
      form.append('file', file)
      // openapi-fetch передаёт FormData как есть; в типе тела — поля формы.
      return unwrap(api.PUT('/settings/organizer/logo', { body: form as unknown as { file: string } }))
    },
    onSuccess: (o) => {
      qc.setQueryData(KEY, o)
      toast.success(t('settings.logoSaved'))
    },
  })
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/settings/organizer/logo')),
    onSuccess: (o) => {
      qc.setQueryData(KEY, o)
      toast.success(t('settings.logoRemoved'))
    },
    onError: (err) => toast.error(errorText(err, tryT)),
  })
  const logo = organizer.logo
  return (
    <section className="fs-settings-section">
      <h3>{t('settings.logo')}</h3>
      <p className="ui-muted">{t('settings.logoHint')}</p>
      {logo ? (
        // ID в адресе — новый логотип не берётся из кеша браузера.
        <img className="fs-logo-preview" src={`/api/v1/settings/organizer/logo?v=${logo.id}`} alt={t('settings.logoAlt')} />
      ) : (
        <p>{t('settings.logoNone')}</p>
      )}
      {upload.isError && <Alert tone="error" title={logoError(upload.error, tryT)} />}
      <div className="fs-row-actions">
        <FileTrigger
          acceptedFileTypes={LOGO_TYPES}
          onSelect={(list) => {
            const file = list?.[0]
            if (file) upload.mutate(file)
          }}
        >
          <Button loading={upload.isPending}>{t(logo ? 'settings.logoReplace' : 'settings.logoUpload')}</Button>
        </FileTrigger>
        {logo && (
          <ConfirmButton question={t('settings.logoRemoveConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
            {t('settings.logoRemove')}
          </ConfirmButton>
        )}
      </div>
    </section>
  )
}

/** Формат номера сертификата (FR-RE-6, решение 130): действует на новые номера. */
function CertificateFormat() {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const key = ['settings', 'certificates']
  const current = useQuery({ queryKey: key, queryFn: () => unwrap(api.GET('/settings/certificates')) })
  const [value, setValue] = useState<string | null>(null)
  const save = useMutation({
    mutationFn: (number_format: string) => unwrap(api.PUT('/settings/certificates', { body: { number_format } })),
    onSuccess: (c) => {
      qc.setQueryData(key, c)
      setValue(null)
      toast.success(t('common.saved'))
    },
  })
  if (!current.data) return current.isError ? <Alert tone="error" title={errorText(current.error, tryT)} /> : null
  const shown = value ?? current.data.number_format
  const invalid = isApiError(save.error, 'validation_failed')
  return (
    <section className="fs-settings-section">
      <h3>{t('settings.certificates')}</h3>
      <form
        noValidate
        className="fs-narrow-form"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate(shown)
        }}
      >
        <TextInput
          name="number_format"
          label={t('settings.certificateFormat')}
          hint={t('settings.certificateFormatHint')}
          value={shown}
          onChange={setValue}
          error={invalid ? t('settings.certificateFormatInvalid') : undefined}
        />
        <p className="ui-muted">{t('settings.certificateExample', { example: current.data.example })}</p>
        {save.isError && !invalid && <Alert tone="error" title={errorText(save.error, tryT)} />}
        <Button variant="primary" type="submit" loading={save.isPending} isDisabled={value === null}>
          {t('common.save')}
        </Button>
      </form>
    </section>
  )
}
