import { zodResolver } from '@hookform/resolvers/zod'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, type ReactNode } from 'react'
import { useController, useFieldArray, useForm, useWatch, type Control } from 'react-hook-form'

import { api, isApiError, unwrap, type Test, type TestBody, type TestPool } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { testSchema, type TestForm } from '@shared/schemas'

import { RadioGroupField, SelectField, SwitchField, TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { CheckboxInput } from '../../ui/inputs'
import { ReadOnly } from '../../ui/readOnly'
import { Tabs } from '../../ui/Tabs'
import { useSoftwareOptions, useVersionOptions } from '../questions/questionRefs'
import { QuestionListEditor } from './QuestionListEditor'
import { emptyRule, errorTab, listTake, poolState, previewRules, testBody, testFields, type TestTab } from './testForm'
import { useRuleTopics, type RuleTopic } from './testRefs'

const LANGS = ['ru', 'kk'] as const

/** Форма тестирования: новое или ещё не назначавшееся (FR-T-1, FR-T-2, FR-T-14, FR-T-16). */
export function TestEditor({ projectId, clientId, defaults, current, submitLabel, locked, certificateSwitch, send, onSaved, onDirtyChange, tab, onTabChange, extraTabs = [] }: {
  projectId: number
  clientId: number
  defaults: TestForm
  /** Сохранённое тестирование: его темы и версия остаются в списках, даже если ушли в архив. */
  current?: Test
  submitLabel: string
  /** Назначавшееся тестирование не меняется (FR-T-14). */
  locked?: boolean
  /**
   * Выдача сертификатов у назначавшегося тестирования меняется и после назначения (решение 130):
   * рабочий переключатель встаёт на место заблокированного поля формы.
   */
  certificateSwitch?: ReactNode
  send: (body: TestBody) => Promise<Test>
  onSaved: (t: Test) => void
  /** Есть ли несохранённые правки. */
  onDirtyChange?: (dirty: boolean) => void
  /** Открытая вкладка — у страницы: после сохранения форма пересоздаётся. */
  tab: TestTab
  onTabChange: (tab: TestTab) => void
  /** Вкладки карточки вне формы: назначения и результаты. */
  extraTabs?: { id: TestTab; title: string; content: ReactNode }[]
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
  const [rows, softwareId, versionId, passMode, source, questionIds, listCount] = useWatch({
    control,
    name: ['rules', 'software_id', 'software_version_id', 'pass_mode', 'question_source', 'question_ids', 'list_count'],
  })
  const byList = source === 'list'

  const topics = useRuleTopics(clientId)
  const software = useSoftwareOptions(current?.software_id ?? null)
  const versions = useVersionOptions(softwareId, [current?.software_version_id ?? null])

  // Подсчёт по тому, что сейчас в форме: автор видит, на каких языках вопросов хватает (FR-T-16).
  const preview = previewRules(rows)
  const version = versionId === '' ? null : Number(versionId)
  const content = byList ? { rules: [], question_ids: questionIds } : { rules: preview.body }
  const hasContent = byList ? questionIds.length > 0 : preview.body.length > 0
  const pool = useQuery({
    queryKey: ['tests', 'preview', projectId, version, content],
    queryFn: () =>
      unwrap(api.POST('/tests/preview', { body: { project_id: projectId, software_version_id: version, ...content } })),
    enabled: hasContent,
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
      if (isApiError(err, 'validation_failed')) onTabChange(errorTab(Object.keys(err.fields), tab))
      // Коды набора означают не то же, что у тем, поэтому свой текст.
      if (isApiError(err, 'validation_failed') && err.fields.question_ids) {
        setError('question_ids', { type: 'server', message: t('list.invalid') })
      }
      // Вопросы могли отключить, пока форма была открыта.
      if (isApiError(err, 'not_enough_questions')) await qc.invalidateQueries({ queryKey: ['tests', 'preview'] })
    },
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')
  const rulesError = formState.errors.rules?.root?.message ?? formState.errors.rules?.message
  const shown = hasContent ? pool.data : undefined
  // Язык, на котором вопросов не хватает, отметить нельзя (FR-T-16).
  const short = (lang: 'ru' | 'kk') =>
    !!shown &&
    (byList
      ? shown[lang] < listTake(listCount, questionIds.length)
      : shown.rules.some((r) => r.needed > 0 && r[lang] < r.needed))

  const main = (
    <>
      <h3 className="fs-subtitle">{t('test.main')}</h3>
      <div className="fs-bilingual">
        <TextField control={control} name="name" label={t('test.nameRu')} hint={t('test.nameHint')} autoComplete="off" />
        <TextField control={control} name="name_kk" label={t('test.nameKk')} autoComplete="off" />
      </div>
      <div className="fs-bilingual">
        <TextAreaField control={control} name="description" label={t('test.descriptionRu')} rows={3} />
        <TextAreaField control={control} name="description_kk" label={t('test.descriptionKk')} rows={3} />
      </div>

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
      {!locked && <SwitchField control={control} name="issue_certificate" label={t('test.certificate')} />}
    </>
  )
  const questions = (
    <>
      <RadioGroupField
        control={control}
        name="question_source"
        label={t('test.source')}
        options={[
          { value: 'rules', label: t('test.sourceRules') },
          { value: 'list', label: t('test.sourceList') },
        ]}
        required
      />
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
      <p className="ui-muted">{t(byList ? 'list.hint' : 'test.rulesHint')}</p>
      {byList ? (
        <QuestionListEditor control={control} clientId={clientId} pool={shown} />
      ) : (
        <>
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
          {shown && <p>{t('test.total', { needed: shown.total_needed, ru: shown.ru, kk: shown.kk })}</p>}
        </>
      )}
      {pool.isError && <Alert tone="error" title={errorText(pool.error, tryT)} />}

      <Languages control={control} short={short} />
    </>
  )

  // Назначавшееся тестирование только для просмотра (FR-T-14): поля отключены целиком, а вкладки
  // и ссылки на вопросы остаются рабочими.
  const frozen = (body: ReactNode) =>
    locked ? (
      <ReadOnly value>
        <fieldset disabled className="fs-readonly">
          {body}
        </fieldset>
      </ReadOnly>
    ) : (
      body
    )

  const submit = handleSubmit(
    (v) => save.mutate(v),
    (errors) => onTabChange(errorTab(Object.keys(errors), tab)),
  )
  // Форма — на каждой вкладке правки (Enter сохраняет), вкладки карточки — вне её.
  const form = (body: ReactNode) => (
    <form noValidate onSubmit={(e) => void submit(e)}>
      {frozen(body)}
    </form>
  )
  const editing = tab === 'main' || tab === 'questions'

  return (
    <div className="fs-question-form">
      <Tabs
        label={t('test.tabs')}
        selectedId={tab}
        onSelect={(id) => onTabChange(id as TestTab)}
        items={[
          {
            id: 'main',
            title: t('test.tabMain'),
            content: (
              <>
                {form(main)}
                {locked && certificateSwitch}
              </>
            ),
          },
          { id: 'questions', title: t('test.tabQuestions'), content: form(questions) },
          ...extraTabs,
        ]}
      />

      {editing && showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      {editing &&
        (locked ? (
          <Alert tone="info" title={t('test.assigned')} />
        ) : (
          <Button variant="primary" loading={save.isPending} onPress={() => void submit()}>
            {submitLabel}
          </Button>
        ))}
    </div>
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
function Languages({ control, short }: { control: Control<TestForm>; short: (lang: 'ru' | 'kk') => boolean }) {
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
        const lacking = short(lang)
        const name = t(lang === 'ru' ? 'test.langRu' : 'test.langKk')
        return (
          <CheckboxInput
            key={lang}
            label={lacking ? t('test.langShort', { lang: name }) : name}
            value={fields[lang].value}
            onChange={fields[lang].onChange}
            disabled={lacking && !fields[lang].value}
          />
        )
      })}
      {error && <p className="ui-field__error">{fieldText(error, tryT)}</p>}
    </fieldset>
  )
}
