import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useController, useFieldArray, useForm, useWatch, type Control } from 'react-hook-form'

import { isApiError, type Question, type QuestionBody } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { Markdown } from '@shared/markdown/Markdown'
import { questionSchema, type QuestionForm } from '@shared/schemas'

import { SelectField, SwitchField, TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { DisableWarning } from '../../components/DisableImpact'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { CheckboxInput } from '../../ui/inputs'
import { ImagesInput } from './images'
import { QUESTION_FIELDS, questionBody } from './questionForm'
import { useSoftwareOptions, useTopicOptions, useVersionOptions } from './questionRefs'

const MIN_OPTIONS = 2
const MAX_OPTIONS = 10

/**
 * Форма вопроса, который ещё не попадал в попытки: новый или правка (FR-Q-4).
 * Проверки повторяет сервер, здесь — только подсказки до отправки.
 */
export function QuestionEditor({ ownerClientId, defaults, current, submitLabel, send, onSaved }: {
  ownerClientId: number | null
  defaults: QuestionForm
  /**
   * Сохранённый вопрос: его ПО и версии остаются в списках, даже если ушли в архив, а при
   * отключении показывается предупреждение (FR-Q-10).
   */
  current?: Pick<Question, 'software_id' | 'version_from_id' | 'version_to_id'> & Partial<Pick<Question, 'id' | 'is_active'>>
  submitLabel: string
  send: (body: QuestionBody) => Promise<Question>
  onSaved: (q: Question) => void
}) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, setValue, getValues, trigger, formState } = useForm<QuestionForm>({
    resolver: zodResolver(questionSchema),
    defaultValues: defaults,
  })
  const options = useFieldArray({ control, name: 'options' })
  const [uploading, setUploading] = useState(false)
  const [type, text, textKk, explanation, explanationKk, softwareId, isActive] = useWatch({
    control,
    name: ['type', 'text', 'text_kk', 'explanation', 'explanation_kk', 'software_id', 'is_active'],
  })
  const topics = useTopicOptions(ownerClientId)
  const software = useSoftwareOptions(current?.software_id ?? null)
  const versions = useVersionOptions(softwareId, [current?.version_from_id ?? null, current?.version_to_id ?? null])

  const save = useMutation({
    mutationFn: (v: QuestionForm) => send(questionBody(v)),
    onSuccess: async (saved) => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['questions', 'list'] }),
        qc.invalidateQueries({ queryKey: ['topics'] }), // количество вопросов в темах
      ])
      onSaved(saved)
    },
    onError: (err) => applyServerErrors(err, setError, QUESTION_FIELDS, tryT),
  })

  const optionsCode =
    formState.errors.options?.root?.message ??
    formState.errors.options?.message ??
    (isApiError(save.error, 'validation_failed') ? save.error.fields.options : undefined)
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')

  /** Заполненность языка зависит от всех его полей сразу — проверяем их вместе при каждой правке. */
  const recheckLanguages = () => {
    if (formState.isSubmitted) void trigger(['text', 'text_kk', 'options'])
  }

  /** У вопроса с одним ответом отметка переносится на выбранный вариант (FR-Q-2). */
  const markCorrect = (index: number, value: boolean) => {
    if (value && getValues('type') === 'single') {
      getValues('options').forEach((_, i) => setValue(`options.${i}.is_correct`, i === index))
    } else {
      setValue(`options.${index}.is_correct`, value)
    }
    if (formState.isSubmitted) void trigger('options')
  }

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-question-form">
      <SelectField control={control} name="topic_id" label={t('question.topic')} options={topics} required />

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

      <SelectField
        control={control}
        name="type"
        label={t('question.type')}
        options={[
          { value: 'single', label: t('question.single') },
          { value: 'multi', label: t('question.multi') },
        ]}
        onChange={() => {
          if (formState.isSubmitted) void trigger('options')
        }}
        required
      />

      <p className="ui-muted">{t('question.languagesHint')}</p>
      <div className="fs-bilingual" onChange={recheckLanguages}>
        <div>
          <TextAreaField control={control} name="text" label={t('question.textRu')} hint={t('question.markdownHint')} rows={4} />
          <Preview text={text} />
        </div>
        <div>
          <TextAreaField control={control} name="text_kk" label={t('question.textKk')} hint={t('question.markdownHint')} rows={4} />
          <Preview text={textKk} />
        </div>
      </div>
      <ImagesField control={control} ownerClientId={ownerClientId} onBusy={setUploading} />

      <fieldset className="fs-options" onChange={recheckLanguages}>
        <legend>{type === 'single' ? t('question.optionsSingle') : t('question.optionsMulti')}</legend>
        {options.fields.map((f, i) => (
          <div key={f.id} className="fs-option">
            <CorrectMark control={control} index={i} onChange={(v) => markCorrect(i, v)} />
            <div className="fs-option__text fs-bilingual">
              <TextAreaField control={control} name={`options.${i}.text`} label={t('question.optionRu', { n: i + 1 })} rows={2} />
              <TextAreaField control={control} name={`options.${i}.text_kk`} label={t('question.optionKk', { n: i + 1 })} rows={2} />
            </div>
            <Button
              size="sm"
              variant="quiet"
              aria-label={t('question.removeOption', { n: i + 1 })}
              isDisabled={options.fields.length <= MIN_OPTIONS}
              onPress={() => options.remove(i)}
            >
              ✕
            </Button>
          </div>
        ))}
        {optionsCode && <Alert tone="error" title={fieldText(optionsCode, tryT)} />}
        <Button size="sm" isDisabled={options.fields.length >= MAX_OPTIONS} onPress={() => options.append({ text: '', text_kk: '', is_correct: false })}>
          {t('question.addOption')}
        </Button>
      </fieldset>

      <div className="fs-inline-fields">
        <TextField control={control} name="weight" label={t('question.weight')} autoComplete="off" required />
        <SelectField
          control={control}
          name="difficulty"
          label={t('question.difficulty')}
          allLabel={t('question.difficultyNone')}
          options={[
            { value: '1', label: t('question.difficulty1') },
            { value: '2', label: t('question.difficulty2') },
            { value: '3', label: t('question.difficulty3') },
          ]}
        />
      </div>

      <div className="fs-bilingual">
        <div>
          <TextAreaField control={control} name="explanation" label={t('question.explanationRu')} hint={t('question.explanationHint')} rows={3} />
          <Preview text={explanation} />
        </div>
        <div>
          <TextAreaField control={control} name="explanation_kk" label={t('question.explanationKk')} hint={t('question.explanationHint')} rows={3} />
          <Preview text={explanationKk} />
        </div>
      </div>
      <SwitchField control={control} name="is_active" label={t('question.active')} hint={t('question.activeHint')} />
      {current?.id !== undefined && current.is_active && !isActive && <DisableWarning questionIds={[current.id]} />}

      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending} isDisabled={uploading}>
        {submitLabel}
      </Button>
    </form>
  )
}

function CorrectMark({ control, index, onChange }: { control: Control<QuestionForm>; index: number; onChange: (v: boolean) => void }) {
  const { t } = useI18n()
  const { field } = useController({ control, name: `options.${index}.is_correct` })
  return <CheckboxInput label={t('question.correct')} value={field.value} onChange={onChange} />
}

function ImagesField({ control, ownerClientId, onBusy }: {
  control: Control<QuestionForm>
  ownerClientId: number | null
  onBusy: (busy: boolean) => void
}) {
  const { field, fieldState } = useController({ control, name: 'image_ids' })
  return (
    <ImagesInput ownerClientId={ownerClientId} value={field.value} onChange={field.onChange} onBusy={onBusy} error={fieldState.error?.message} />
  )
}

/** Как текст увидит тестируемый (FR-Q-6). */
function Preview({ text }: { text: string }) {
  const { t } = useI18n()
  if (!/[*_`>#[<\n]|^\s*(\d+\.|-)\s/.test(text)) return null // без разметки предпросмотр повторял бы поле
  return (
    <figure className="fs-preview">
      <figcaption className="ui-muted">{t('question.preview')}</figcaption>
      <Markdown text={text} />
    </figure>
  )
}
