import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useLocation } from 'wouter'

import { api, unwrap, type Question } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Card, Result, Tag } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { toast } from '../../ui/toast'
import { QuestionEditor } from './QuestionEditor'
import { QuestionHistory as History } from './QuestionHistory'
import { questionToForm } from './questionForm'
import { UsedQuestion } from './UsedQuestion'

/** Карточка вопроса: правка до первой попытки, копия «на основе» и удаление (FR-Q-4, FR-Q-7). */
export default function QuestionPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const question = useQuery({
    queryKey: ['questions', id],
    queryFn: () => unwrap(api.GET('/questions/{questionId}', { params: { path: { questionId: id } } })),
  })

  if (question.isLoading) return <Loading label={t('common.loading')} />
  if (question.isError || !question.data) return <Result title={errorText(question.error, tryT)} />
  const q = question.data
  const used = q.first_used_at !== null

  return (
    <Card
      title={t('question.title', { id: q.id })}
      extra={
        <Link href={`/topics/${q.topic_id}?tab=questions`} className="ui-link">
          {t('question.toTopic', { name: q.topic_name })}
        </Link>
      }
    >
      <p className="ui-muted">
        {q.owner_name ? t('topic.ownerClient', { name: q.owner_name }) : t('topics.library')} ·{' '}
        {t('question.createdAt', { at: formatDateTime(q.created_at) })} ·{' '}
        {q.is_active ? <Tag tone="success">{t('question.statusActive')}</Tag> : <Tag>{t('question.statusInactive')}</Tag>}{' '}
        {q.first_used_at && <Tag tone="accent">{t('question.usedSince', { at: formatDateTime(q.first_used_at) })}</Tag>}
      </p>
      {q.source_question_id !== null && (
        <p>
          {t('question.copyOf')}{' '}
          <Link href={`/questions/${q.source_question_id}`} className="ui-link">
            {t('question.number', { id: q.source_question_id })}
          </Link>
        </p>
      )}
      {used ? (
        <UsedQuestion key={q.updated_at} question={q} />
      ) : (
        <QuestionEditor
          key={`${q.id}:${q.updated_at}`}
          ownerClientId={q.owner_client_id}
          defaults={questionToForm(q)}
          current={q}
          submitLabel={t('common.save')}
          send={(body) => unwrap(api.PUT('/questions/{questionId}', { params: { path: { questionId: q.id } }, body }))}
          onSaved={(saved) => {
            qc.setQueryData(['questions', q.id], saved)
            toast.success(t('common.saved'))
          }}
        />
      )}
      <Actions question={q} />
      <History id={q.id} version={q.updated_at} />
    </Card>
  )
}

function Actions({ question: q }: { question: Question }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const refresh = () =>
    Promise.all([qc.invalidateQueries({ queryKey: ['questions', 'list'] }), qc.invalidateQueries({ queryKey: ['topics'] })])
  const onError = (err: unknown) => toast.error(errorText(err, tryT))

  const clone = useMutation({
    mutationFn: () => unwrap(api.POST('/questions/{questionId}/clone', { params: { path: { questionId: q.id } } })),
    onSuccess: async (copy) => {
      qc.setQueryData(['questions', copy.id], copy)
      await refresh()
      toast.success(t('question.cloned', { id: copy.id }))
      navigate(`/questions/${copy.id}`)
    },
    onError,
  })
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/questions/{questionId}', { params: { path: { questionId: q.id } } })),
    onSuccess: async () => {
      navigate(`/topics/${q.topic_id}?tab=questions`)
      qc.removeQueries({ queryKey: ['questions', q.id] })
      await refresh()
      toast.success(t('question.deleted'))
    },
    onError,
  })

  return (
    <div className="fs-section">
      <p className="ui-muted">{t('question.cloneHint')}</p>
      <div className="fs-row-actions">
        <Button onPress={() => clone.mutate()} loading={clone.isPending}>
          {t('question.clone')}
        </Button>
        {q.first_used_at === null && (
          <ConfirmButton question={t('question.deleteConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
            {t('question.delete')}
          </ConfirmButton>
        )}
      </div>
    </div>
  )
}
