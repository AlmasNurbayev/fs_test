import { zodResolver } from '@hookform/resolvers/zod'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { useController, useFieldArray, useForm, useWatch, type Control } from 'react-hook-form'

import { api, isApiError, unwrap, type Test, type TestBody, type TestPool } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { testSchema, type TestForm } from '@shared/schemas'

import { SelectField, SwitchField, TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { CheckboxInput } from '../../ui/inputs'
import { useSoftwareOptions, useVersionOptions } from '../questions/questionRefs'
import { emptyRule, poolState, previewRules, testBody, testFields } from './testForm'
import { useRuleTopics, type RuleTopic } from './testRefs'

const LANGS = ['ru', 'kk'] as const

/** Форма тестирования: новое или ещё не назначавшееся (FR-T-1, FR-T-2, FR-T-14, FR-T-16). */
export function TestEditor({ projectId, clientId, defaults, current, submitLabel, locked, send, onSaved, onDirtyChange }: {
  projectId: number
  clientId: number
  defaults: TestForm
  /** Сохранённое тестирование: его темы и версия остаются в списках, даже если ушли в архив. */
  current?: Test
  submitLabel: string
  /** Назначавшееся тестирование не меняется (FR-T-14). */
  locked?: boolean
  send: (body: TestBody) => Promise<Test>
  onSaved: (t: Test) => void
  /** Есть ли несохранённые правки. */
  onDirtyChange?: (dirty: boolean) => void
}) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, setValue, formState } = useForm<TestForm>({
    resolver: zodResolver(testSchema),
    defaultValues: defaults,
  })
  const { isDirty } = formState
  useEffect(() => onDirtyChange?.(isDirty), [isDirty, onDirtyChange])
  const rules = useFieldArray({ control, name: 'rules' })
  const [rows, softwareId, versionId, passMode] = useWatch({
    control,
    name: ['rules', 'software_id', 'software_version_id', 'pass_mode'],
  })
  const topics = useRuleTopics(clientId)
  const software = useSoftwareOptions(current?.software_id ?? null)
  const versions = useVersionOptions(softwareId, [current?.software_version_id ?? null])

  // Подсчёт по тому, что сейчас в форме: автор видит, на каких языках вопросов хватает (FR-T-16).
  const preview = previewRules(rows)
  const version = versionId === '' ? null : Number(versionId)
  const pool = useQuery({
    queryKey: ['tests', 'preview', projectId, version, preview.body],
    queryFn: () =>
      unwrap(api.POST('/tests/preview', { body: { project_id: projectId, software_version_id: version, rules: preview.body } })),
    enabled: preview.body.length > 0,
    placeholderData: keepPreviousData,
    retry: false,
  })
  const poolRow = (row: number) => {
    const i = preview.rows.indexOf(row)
    return i < 0 ? undefined : pool.data?.rules[i]
  }

  const save = useMutation({
    mutationFn: (v: TestForm) => send(testBody(v)),
    onSuccess: async (saved) => {
      await qc.invalidateQueries({ queryKey: ['tests', 'list'] })
      onSaved(saved)
    },
    onError: async (err) => {
      applyServerErrors(err, setError, testFields(rows.length), tryT)
      // Вопросы могли отключить, пока форма была открыта.
      if (isApiError(err, 'not_enough_questions')) await qc.invalidateQueries({ queryKey: ['tests', 'preview'] })
    },
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')
  const rulesError = formState.errors.rules?.root?.message ?? formState.errors.rules?.message

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-question-form">
      <h3 className="fs-subtitle">{t('test.main')}</h3>
      <div className="fs-bilingual">
        <TextField control={control} name="name" label={t('test.nameRu')} hint={t('test.nameHint')} autoComplete="off" />
        <TextField control={control} name="name_kk" label={t('test.nameKk')} autoComplete="off" />
      </div>
      <div className="fs-bilingual">
        <TextAreaField control={control} name="description" label={t('test.descriptionRu')} rows={3} />
        <TextAreaField control={control} name="description_kk" label={t('test.descriptionKk')} rows={3} />
      </div>

      <h3 className="fs-subtitle">{t('test.rules')}</h3>
      <p className="ui-muted">{t('test.rulesHint')}</p>
      <div className="fs-inline-fields">
        <SelectField
          control={control}
          name="software_id"
          label={t('test.software')}
          allLabel={t('test.anySoftware')}
          options={software}
          onChange={() => setValue('software_version_id', '')}
        />
        {softwareId !== '' && (
          <SelectField control={control} name="software_version_id" label={t('test.version')} options={versions} required />
        )}
      </div>
      {rules.fields.map((f, i) => (
        <Rule
          key={f.id}
          control={control}
          index={i}
          topics={topics}
          selected={rows[i]?.topic_id ?? ''}
          pool={poolRow(i)}
          ratio={pool.data?.reserve_ratio ?? 1}
          onRemove={rules.fields.length > 1 ? () => rules.remove(i) : undefined}
        />
      ))}
      {rulesError && <p className="ui-field__error">{fieldText(rulesError, tryT)}</p>}
      <Button onPress={() => rules.append(emptyRule)}>{t('test.addRule')}</Button>
      {pool.data && preview.body.length > 0 && (
        <p>{t('test.total', { needed: pool.data.total_needed, ru: pool.data.ru, kk: pool.data.kk })}</p>
      )}
      {pool.isError && <Alert tone="error" title={errorText(pool.error, tryT)} />}

      <Languages control={control} pool={preview.body.length > 0 ? pool.data : undefined} />

      <h3 className="fs-subtitle">{t('test.settings')}</h3>
      <div className="fs-inline-fields">
        <TextField control={control} name="time_limit_min" label={t('test.timeLimit')} hint={t('test.timeLimitHint')} />
        <SelectField
          control={control}
          name="pass_mode"
          label={t('test.passMode')}
          options={[
            { value: 'percent', label: t('test.passPercent') },
            { value: 'points', label: t('test.passPoints') },
          ]}
          required
        />
        <TextField control={control} name="pass_score" label={`${t('test.passScore')}${passMode === 'percent' ? ', %' : ''}`} required />
        <TextField control={control} name="max_attempts" label={t('test.maxAttempts')} required />
      </div>
      <SelectField
        control={control}
        name="result_visibility"
        label={t('test.resultVisibility')}
        options={(['none', 'summary', 'review', 'review_with_answers'] as const).map((v) => ({
          value: v,
          label: t(`test.result.${v}`),
        }))}
        required
      />
      <SwitchField control={control} name="shuffle_questions" label={t('test.shuffleQuestions')} />
      <SwitchField control={control} name="shuffle_options" label={t('test.shuffleOptions')} />
      <SwitchField control={control} name="issue_certificate" label={t('test.certificate')} />

      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      {locked ? (
        <Alert tone="info" title={t('test.assigned')} />
      ) : (
        <Button variant="primary" type="submit" loading={save.isPending}>
          {submitLabel}
        </Button>
      )}
    </form>
  )
}

/** Правило «тема → N вопросов» и сколько вопросов под него есть (FR-T-2, FR-T-4). */
function Rule({ control, index, topics, selected, pool, ratio, onRemove }: {
  control: Control<TestForm>
  index: number
  topics: RuleTopic[]
  selected: string
  pool?: TestPool['rules'][number]
  ratio: number
  onRemove?: () => void
}) {
  const { t } = useI18n()
  const subtopics = useController({ control, name: `rules.${index}.include_subtopics` }).field
  const count = useWatch({ control, name: `rules.${index}.question_count` })
  const topic = topics.find((x) => x.value === selected)
  // Темы из архива не предлагаются, но уже выбранная остаётся видна (FR-ARC-2).
  const options = topics.filter((x) => x.active || x.value === selected)
  const nested = pool && pool.needed > (Number(count) || 0)

  return (
    <fieldset className="fs-rule">
      <div className="fs-inline-fields">
        <SelectField control={control} name={`rules.${index}.topic_id`} label={t('test.topic')} options={options} required />
        <CheckboxInput label={t('test.subtopics')} value={subtopics.value} onChange={subtopics.onChange} />
        <TextField control={control} name={`rules.${index}.question_count`} label={t('test.count')} required />
        {onRemove && (
          <Button variant="quiet" onPress={onRemove}>
            {t('test.removeRule')}
          </Button>
        )}
      </div>
      {topic?.clientName && <Tag tone="accent">{t('test.clientMaterial', { name: topic.clientName })}</Tag>}
      {pool && (
        <div className="fs-rule__pool">
          <span className="ui-muted">{t('test.available', { ru: pool.ru, kk: pool.kk })}</span>
          {nested && <span className="ui-muted">{t('test.neededWithSubtopics', { needed: pool.needed })}</span>}
          {pool.needed > 0 && <PoolWarnings control={control} pool={pool} ratio={ratio} />}
        </div>
      )}
    </fieldset>
  )
}

/** Нехватка и малый запас — только по отмеченным языкам. */
function PoolWarnings({ control, pool, ratio }: { control: Control<TestForm>; pool: TestPool['rules'][number]; ratio: number }) {
  const { t } = useI18n()
  const [ru, kk] = useWatch({ control, name: ['lang_ru', 'lang_kk'] })
  const checked = { ru, kk }
  return LANGS.map((lang) => {
    const state = poolState(pool[lang], pool.needed, ratio)
    if (!checked[lang] || state === 'ok') return null
    const suffix = lang === 'ru' ? 'Ru' : 'Kk'
    return (
      <span key={lang} className={state === 'short' ? 'ui-field__error' : 'fs-warning'}>
        {t(`test.${state === 'short' ? 'short' : 'repeats'}${suffix}`, { have: pool[lang], needed: pool.needed })}
      </span>
    )
  })
}

/** Языки прохождения: язык, на котором вопросов не хватает, отметить нельзя (FR-T-16). */
function Languages({ control, pool }: { control: Control<TestForm>; pool?: TestPool }) {
  const { t, tryT } = useI18n()
  const ru = useController({ control, name: 'lang_ru' })
  const kk = useController({ control, name: 'lang_kk' })
  const fields = { ru: ru.field, kk: kk.field }
  const error = ru.fieldState.error?.message
  return (
    <fieldset className="fs-languages">
      <legend className="fs-subtitle">{t('test.languages')}</legend>
      <p className="ui-muted">{t('test.languagesHint')}</p>
      {LANGS.map((lang) => {
        const short = !!pool?.rules.some((r) => r.needed > 0 && r[lang] < r.needed)
        const name = t(lang === 'ru' ? 'test.langRu' : 'test.langKk')
        return (
          <CheckboxInput
            key={lang}
            label={short ? t('test.langShort', { lang: name }) : name}
            value={fields[lang].value}
            onChange={fields[lang].onChange}
            disabled={short && !fields[lang].value}
          />
        )
      })}
      {error && <p className="ui-field__error">{fieldText(error, tryT)}</p>}
    </fieldset>
  )
}
