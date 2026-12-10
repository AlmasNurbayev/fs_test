import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { FileTrigger } from 'react-aria-components'
import { useForm, useWatch } from 'react-hook-form'
import { z } from 'zod'

import { api, isApiError, unwrap } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'

import { ClientPicker } from '../../../components/ClientPicker'
import { RadioGroupField, SelectField } from '../../../form/fields'
import { applyServerErrors } from '../../../form/serverErrors'
import { useI18n } from '../../../i18n'
import { Button } from '../../../ui/Button'
import { Alert } from '../../../ui/Card'
import { useSoftwareOptions, useTopicTree, useVersionOptions } from '../questionRefs'
import { fileErrorCode, formatSize, uploadBody } from './importUtils'
import { NewTopicModal } from './NewTopicModal'

const MAX_XLSX = 20 * 1024 * 1024
const MAX_ZIP = 200 * 1024 * 1024

// Права выбираются осознанно: значения по умолчанию у них нет (FR-IMP-1). Права, тема, ПО и
// версии нужны только для новых вопросов: «обновить существующие» находит вопросы по ID и их
// не меняет (решение 113).
const schema = z
  .object({
    rights: z.enum(['yes', 'no']).optional(),
    client_id: z.string(),
    topic_id: z.string(),
    software_id: z.string(),
    version_from_id: z.string(),
    version_to_id: z.string(),
    mode: z.enum(['add', 'update']),
  })
  .check((ctx) => {
    const v = ctx.value
    if (v.mode === 'update') return
    const required = (path: 'rights' | 'client_id' | 'topic_id' | 'version_from_id') =>
      ctx.issues.push({ code: 'custom', input: v, path: [path], message: 'required' })
    if (v.rights === undefined) required('rights')
    if (v.topic_id === '') required('topic_id')
    if (v.rights === 'yes' && v.client_id === '') required('client_id')
    if (v.software_id !== '' && v.version_from_id === '') required('version_from_id')
  })
type Form = z.infer<typeof schema>

const FIELDS = ['topic_id', 'software_id', 'version_from_id', 'version_to_id', 'mode'] as const

/**
 * Шаг 1 импорта: режим, затем для новых вопросов — владелец, тема, ПО и версии, и файл
 * (раздел 5.3 требований). Для обновления существующих — только файл (решение 113).
 */
export function ImportForm({ onUploaded }: { onUploaded: (importId: number) => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, setValue, formState } = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: { rights: undefined, client_id: '', topic_id: '', software_id: '', version_from_id: '', version_to_id: '', mode: 'add' },
  })
  const [rights, clientId, softwareId, mode] = useWatch({ control, name: ['rights', 'client_id', 'software_id', 'mode'] })
  const [file, setFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const [newTopic, setNewTopic] = useState(false)

  // Владелец известен, когда выбраны права и (для «да») клиент.
  const ownerKnown = rights === 'no' || (rights === 'yes' && clientId !== '')
  const ownerClientId = rights === 'yes' && clientId !== '' ? Number(clientId) : null
  const tree = useTopicTree(ownerClientId, true)
  const software = useSoftwareOptions(null)
  const versions = useVersionOptions(softwareId, [])

  const upload = useMutation({
    mutationFn: (v: Form) => {
      if (!file) throw new Error('no file')
      const body = uploadBody(
        v.mode === 'update'
          ? { mode: 'update' }
          : {
              mode: 'add',
              ownerClientId,
              topicId: Number(v.topic_id),
              softwareId: v.software_id ? Number(v.software_id) : null,
              versionFromId: v.version_from_id ? Number(v.version_from_id) : null,
              versionToId: v.version_to_id ? Number(v.version_to_id) : null,
            },
        file,
      )
      return unwrap(api.POST('/imports', { body: body as never }))
    },
    onSuccess: async (preview) => {
      await qc.invalidateQueries({ queryKey: ['imports'] })
      onUploaded(preview.id)
    },
    onError: (err) => {
      if (applyServerErrors(err, setError, FIELDS, tryT)) return
      if (isApiError(err, 'client_archived')) setError('client_id', { type: 'server', message: t('error.client_archived') })
      if (isApiError(err, 'topic_archived')) setError('topic_id', { type: 'server', message: t('error.topic_archived') })
    },
  })

  const pick = (list: FileList | null) => {
    const f = list?.[0]
    setFileError(null)
    if (!f) return
    const isZip = f.name.toLowerCase().endsWith('.zip')
    const isXlsx = f.name.toLowerCase().endsWith('.xlsx')
    if (!isZip && !isXlsx) setFileError(t('import.file.not_spreadsheet'))
    else if (f.size > (isZip ? MAX_ZIP : MAX_XLSX)) setFileError(t('field.too_large', { mb: isZip ? 200 : 20 }))
    else setFile(f)
  }

  const submit = handleSubmit((v) => {
    if (!file) {
      setFileError(fieldText('required', tryT))
      return
    }
    upload.mutate(v)
  })

  const code = isApiError(upload.error, 'import_file_invalid') ? fileErrorCode(upload.error.details) : undefined
  const showAlert = upload.isError && !isApiError(upload.error, 'validation_failed') && !isApiError(upload.error, 'client_archived') && !isApiError(upload.error, 'topic_archived')

  return (
    <>
      <form noValidate onSubmit={submit} className="fs-import-form">
        <RadioGroupField
          control={control}
          name="mode"
          label={t('import.mode')}
          options={[
            { value: 'add', label: t('import.modeAdd') },
            { value: 'update', label: t('import.modeUpdate') },
          ]}
        />
        {mode === 'update' ? (
          <Alert tone="warning" title={t('import.updateWarning')}>
            {t('import.updateHint')}
          </Alert>
        ) : (
          <>
          <RadioGroupField
            control={control}
            name="rights"
            label={t('import.rights')}
            hint={t('import.rightsHint')}
            options={[
              { value: 'yes', label: t('common.yes') },
              { value: 'no', label: t('import.rightsNo') },
            ]}
            required
          />
          {rights === 'yes' && (
            <div className="ui-field">
              <ClientPicker
                label={t('import.client')}
                value={clientId === '' ? undefined : Number(clientId)}
                onChange={(v) => {
                  if (v === 'all') return
                  setValue('client_id', String(v), { shouldValidate: formState.isSubmitted })
                  setValue('topic_id', '')
                }}
              />
              {formState.errors.client_id?.message && (
                <div className="ui-field__error" role="alert">
                  {fieldText(formState.errors.client_id.message, tryT)}
                </div>
              )}
            </div>
          )}

          {ownerKnown && (
            <div className="fs-inline-fields fs-import-topic">
              <SelectField control={control} name="topic_id" label={t('import.topic')} options={tree.options} required />
              <Button onPress={() => setNewTopic(true)}>{t('import.newTopic')}</Button>
            </div>
          )}
          {ownerKnown && tree.empty && <p className="ui-muted">{t('import.noTopics')}</p>}

          <div className="fs-inline-fields">
            <SelectField
              control={control}
              name="software_id"
              label={t('question.software')}
              allLabel={t('question.noSoftware')}
              options={software}
              onChange={() => {
                setValue('version_from_id', '')
                setValue('version_to_id', '')
              }}
            />
            {softwareId !== '' && (
              <>
                <SelectField control={control} name="version_from_id" label={t('question.versionFrom')} options={versions} required />
                <SelectField control={control} name="version_to_id" label={t('question.versionTo')} allLabel={t('question.versionToAny')} options={versions} />
              </>
            )}
          </div>
          </>
        )}

        <div className="ui-field">
          <span className="ui-field__label">{t('import.file')}</span>
          <div className="fs-import-file">
            <FileTrigger acceptedFileTypes={['.xlsx', '.zip']} onSelect={pick}>
              <Button>{file ? t('import.fileChange') : t('import.fileChoose')}</Button>
            </FileTrigger>
            {file && <span>{t('import.fileInfo', { name: file.name, size: formatSize(file.size) })}</span>}
          </div>
          <p className="ui-muted">{t('import.fileHint')}</p>
          {fileError && (
            <div className="ui-field__error" role="alert">
              {fileError}
            </div>
          )}
        </div>

        {code && <Alert tone="error" title={t('error.import_file_invalid')}>{tryT(`import.file.${code}`) ?? code}</Alert>}
        {showAlert && !code && <Alert tone="error" title={errorText(upload.error, tryT)} />}

        <div className="fs-import-actions">
          <Button variant="primary" type="submit" loading={upload.isPending}>
            {t('import.upload')}
          </Button>
          <a className="ui-link" href="/api/v1/imports/template" download>
            {t('import.template')}
          </a>
        </div>
      </form>
      {newTopic && (
        <NewTopicModal
          ownerClientId={ownerClientId}
          onClose={() => setNewTopic(false)}
          onCreated={(topic) => {
            setValue('topic_id', String(topic.id), { shouldValidate: true })
            setNewTopic(false)
          }}
        />
      )}
    </>
  )
}
