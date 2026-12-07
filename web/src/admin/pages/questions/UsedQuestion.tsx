import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { api, isApiError, unwrap, type Question } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { Markdown } from '@shared/markdown/Markdown'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { Select, SwitchInput } from '../../ui/inputs'
import { toast } from '../../ui/toast'
import { questionBody, questionToForm, versionRange } from './questionForm'
import { ImageList } from './images'
import { useTopicOptions, useVersionOptions } from './questionRefs'

/**
 * Вопрос, уже попадавший в попытки (FR-Q-7): содержимое только для чтения, меняются тема,
 * «версия по» (FR-Q-11) и активность. Запрет проверяет сервер.
 */
export function UsedQuestion({ question: q }: { question: Question }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [topicId, setTopicId] = useState<string | undefined>(String(q.topic_id))
  const [versionTo, setVersionTo] = useState(q.version_to_id === null ? undefined : String(q.version_to_id))
  const [active, setActive] = useState(q.is_active)
  const topics = useTopicOptions(q.owner_client_id)
  const versions = useVersionOptions(q.software_id === null ? '' : String(q.software_id), [q.version_from_id, q.version_to_id])

  const save = useMutation({
    mutationFn: () =>
      unwrap(
        api.PUT('/questions/{questionId}', {
          params: { path: { questionId: q.id } },
          body: {
            ...questionBody(questionToForm(q)),
            topic_id: Number(topicId),
            version_to_id: versionTo === undefined ? null : Number(versionTo),
            is_active: active,
          },
        }),
      ),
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
            <Markdown text={q.text} />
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
              {q.options.map((o, i) => (
                // Варианты использованного вопроса не меняются и не переставляются.
                <li key={i}>
                  {o.text} {o.is_correct && <Tag tone="success">{t('question.correct')}</Tag>}
                </li>
              ))}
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
          <dd>{q.explanation ? <Markdown text={q.explanation} /> : '—'}</dd>
        </div>
      </dl>

      <form
        noValidate
        className="fs-narrow-form fs-section"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate()
        }}
      >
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
        {save.isError && !isApiError(save.error, 'validation_failed') && <Alert tone="error" title={errorText(save.error, tryT)} />}
        <Button variant="primary" type="submit" loading={save.isPending}>
          {t('common.save')}
        </Button>
      </form>
    </>
  )
}
