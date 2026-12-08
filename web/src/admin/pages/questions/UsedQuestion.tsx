import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'

import { api, isApiError, unwrap, type Question } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { Markdown } from '@shared/markdown/Markdown'
import { textOrNull } from '@shared/schemas'

import { DisableWarning } from '../../components/DisableImpact'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { Select, SwitchInput, TextAreaInput } from '../../ui/inputs'
import { toast } from '../../ui/toast'
import { questionBody, questionToForm, versionRange } from './questionForm'
import { ImageList } from './images'
import { useTopicOptions, useVersionOptions } from './questionRefs'

/**
 * Вопрос, уже попадавший в попытки (FR-Q-7): содержимое только для чтения, меняются тема,
 * «версия по» (FR-Q-11) и активность, а отсутствовавший язык можно добавить (FR-LANG-4).
 * Запрет проверяет сервер.
 */
export function UsedQuestion({ question: q }: { question: Question }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [topicId, setTopicId] = useState<string | undefined>(String(q.topic_id))
  const [versionTo, setVersionTo] = useState(q.version_to_id === null ? undefined : String(q.version_to_id))
  const [active, setActive] = useState(q.is_active)
  const [newText, setNewText] = useState('')
  const [newOptions, setNewOptions] = useState(() => q.options.map(() => ''))
  const [newExplanation, setNewExplanation] = useState('')
  // Чего нет у вопроса; пояснение добавляется только как перевод имеющегося.
  const addLang: Lang | undefined = !q.text ? 'ru' : !q.text_kk ? 'kk' : undefined
  const explainLang: Lang | undefined =
    !q.explanation && q.explanation_kk ? 'ru' : !q.explanation_kk && q.explanation ? 'kk' : undefined
  const topics = useTopicOptions(q.owner_client_id)
  const versions = useVersionOptions(q.software_id === null ? '' : String(q.software_id), [q.version_from_id, q.version_to_id])

  const save = useMutation({
    mutationFn: () => {
      const current = questionBody(questionToForm(q))
      if (addLang) {
        const key = addLang === 'ru' ? 'text' : 'text_kk'
        current[key] = textOrNull(newText)
        current.options = current.options.map((o, i) => ({ ...o, [key]: textOrNull(newOptions[i] ?? '') }))
      }
      if (explainLang) current[explainLang === 'ru' ? 'explanation' : 'explanation_kk'] = textOrNull(newExplanation)
      return unwrap(
        api.PUT('/questions/{questionId}', {
          params: { path: { questionId: q.id } },
          body: {
            ...current,
            topic_id: Number(topicId),
            version_to_id: versionTo === undefined ? null : Number(versionTo),
            is_active: active,
          },
        }),
      )
    },
    onSuccess: async (saved) => {
      qc.setQueryData(['questions', q.id], saved)
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['questions', 'list'] }),
        qc.invalidateQueries({ queryKey: ['topics'] }),
      ])
      toast.success(t('common.saved'))
    },
  })
  const fields = isApiError(save.error, 'validation_failed') ? save.error.fields : {}
  const fieldError = (name: string) => (fields[name] ? fieldText(fields[name], tryT) : undefined)

  return (
    <>
      <Alert tone="info" title={t('question.usedHint')} />
      <dl className="fs-details">
        <div>
          <dt>{t('question.type')}</dt>
          <dd>{t(q.type === 'single' ? 'question.single' : 'question.multi')}</dd>
        </div>
        <div>
          <dt>{t('question.text')}</dt>
          <dd>
            <Texts ru={q.text && <Markdown text={q.text} />} kk={q.text_kk && <Markdown text={q.text_kk} />} />
          </dd>
        </div>
        {q.images.length > 0 && (
          <div>
            <dt>{t('question.images')}</dt>
            <dd>
              <ImageList ids={q.images.map((i) => i.id)} />
            </dd>
          </div>
        )}
        <div>
          <dt>{t('question.options')}</dt>
          <dd>
            <ul className="fs-answers">
              {q.options.map((o, i) => {
                const correct = o.is_correct && <Tag tone="success">{t('question.correct')}</Tag>
                return (
                  // Варианты использованного вопроса не меняются и не переставляются.
                  <li key={i}>
                    {o.text && (
                      <>
                        {o.text} {correct}
                      </>
                    )}
                    {/* Без русского текста отметка стоит рядом с казахским. */}
                    <Texts ru={null} kk={o.text_kk && (o.text ? o.text_kk : <>{o.text_kk} {correct}</>)} />
                  </li>
                )
              })}
            </ul>
          </dd>
        </div>
        <div>
          <dt>{t('question.weight')}</dt>
          <dd>{String(q.weight).replace('.', ',')}</dd>
        </div>
        <div>
          <dt>{t('question.difficulty')}</dt>
          <dd>{q.difficulty ?? t('question.difficultyNone')}</dd>
        </div>
        <div>
          <dt>{t('question.software')}</dt>
          <dd>{versionRange(q) ?? t('question.noSoftware')}</dd>
        </div>
        <div>
          <dt>{t('question.explanation')}</dt>
          <dd>
            {q.explanation || q.explanation_kk ? (
              <Texts
                ru={q.explanation && <Markdown text={q.explanation} />}
                kk={q.explanation_kk && <Markdown text={q.explanation_kk} />}
              />
            ) : (
              '—'
            )}
          </dd>
        </div>
      </dl>

      <form
        noValidate
        className="fs-question-form fs-section"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
        {(addLang || explainLang) && (
          <fieldset className="fs-options">
            <legend>{t(addTitle(addLang, explainLang))}</legend>
            <p className="ui-muted">{t('question.translationOnce')}</p>
            {addLang && (
              <>
                <Pair source={<Markdown text={(addLang === 'ru' ? q.text_kk : q.text) ?? ''} />}>
                  <TextAreaInput
                    name={addLang === 'ru' ? 'text' : 'text_kk'}
                    label={t(addLang === 'ru' ? 'question.textRu' : 'question.textKk')}
                    value={newText}
                    onChange={setNewText}
                    error={fieldError(addLang === 'ru' ? 'text' : 'text_kk')}
                    rows={3}
                  />
                </Pair>
                {q.options.map((o, i) => (
                  // Варианты использованного вопроса не меняются и не переставляются.
                  <Pair key={i} source={addLang === 'ru' ? o.text_kk : o.text}>
                    <TextAreaInput
                      name={`options.${i}.${addLang === 'ru' ? 'text' : 'text_kk'}`}
                      label={t(addLang === 'ru' ? 'question.optionRu' : 'question.optionKk', { n: i + 1 })}
                      value={newOptions[i] ?? ''}
                      onChange={(v) => setNewOptions((all) => all.map((x, j) => (j === i ? v : x)))}
                      rows={2}
                    />
                  </Pair>
                ))}
                {fields.options && <Alert tone="error" title={fieldText(fields.options, tryT)} />}
              </>
            )}
            {explainLang && (
              <Pair source={<Markdown text={(explainLang === 'ru' ? q.explanation_kk : q.explanation) ?? ''} />}>
                <TextAreaInput
                  name={explainLang === 'ru' ? 'explanation' : 'explanation_kk'}
                  label={t(explainLang === 'ru' ? 'question.explanationRu' : 'question.explanationKk')}
                  value={newExplanation}
                  onChange={setNewExplanation}
                  error={fieldError(explainLang === 'ru' ? 'explanation' : 'explanation_kk')}
                  rows={3}
                />
              </Pair>
            )}
          </fieldset>
        )}
        <Select label={t('question.topic')} value={topicId} onChange={setTopicId} options={topics} error={fieldError('topic_id')} required />
        {q.software_id !== null && (
          <Select
            label={t('question.versionTo')}
            allLabel={t('question.versionToAny')}
            value={versionTo}
            onChange={setVersionTo}
            options={versions}
            error={fieldError('version_to_id')}
          />
        )}
        <SwitchInput label={t('question.active')} hint={t('question.activeHint')} value={active} onChange={setActive} />
        {q.is_active && !active && <DisableWarning questionIds={[q.id]} />}
        {save.isError && !isApiError(save.error, 'validation_failed') && <Alert tone="error" title={errorText(save.error, tryT)} />}
        <Button variant="primary" type="submit" loading={save.isPending}>
          {t('common.save')}
        </Button>
      </form>
    </>
  )
}

type Lang = 'ru' | 'kk'

function addTitle(addLang: Lang | undefined, explainLang: Lang | undefined) {
  if (addLang) return addLang === 'ru' ? 'question.addRu' : 'question.addKk'
  return explainLang === 'ru' ? 'question.addExplanationRu' : 'question.addExplanationKk'
}

/** Заполненные языки одного текста: русский как есть, казахский — с пометкой. */
function Texts({ ru, kk }: { ru: ReactNode; kk: ReactNode }) {
  return (
    <>
      {ru}
      {kk && <Kazakh>{kk}</Kazakh>}
    </>
  )
}

/** Казахский текст с пометкой языка. */
function Kazakh({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  return (
    <div className="fs-translation" lang="kk">
      <span className="ui-muted">{t('question.kk')}</span>
      {children}
    </div>
  )
}

/** Имеющийся текст и поле того же текста на другом языке рядом (FR-LANG-3). */
function Pair({ source, children }: { source: ReactNode; children: ReactNode }) {
  return (
    <div className="fs-bilingual">
      <div className="fs-source">{source}</div>
      {children}
    </div>
  )
}
