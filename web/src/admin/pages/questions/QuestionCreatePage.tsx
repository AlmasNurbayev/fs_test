import { useQuery } from '@tanstack/react-query'
import { Link, useLocation, useSearch } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Alert, Card, Result } from '../../ui/Card'
import { toast } from '../../ui/toast'
import { NotFoundPage } from '../NotFoundPage'
import { QuestionEditor } from './QuestionEditor'
import { emptyQuestion } from './questionForm'

/** Новый вопрос в теме `?topic=ID`: владелец вопроса — владелец темы (FR-OWN-1). */
export default function QuestionCreatePage() {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const topicId = Number(new URLSearchParams(useSearch()).get('topic'))
  const valid = Number.isInteger(topicId) && topicId > 0
  const card = useQuery({
    queryKey: ['topics', topicId],
    queryFn: () => unwrap(api.GET('/topics/{topicId}', { params: { path: { topicId } } })),
    enabled: valid,
  })

  if (!valid) return <NotFoundPage />
  if (card.isLoading) return <Loading label={t('common.loading')} />
  if (card.isError || !card.data) return <Result title={errorText(card.error, tryT)} />
  const topic = card.data.topic

  return (
    <Card
      title={t('question.new')}
      extra={
        <Link href={`/topics/${topic.id}?tab=questions`} className="ui-link">
          {t('question.toTopic', { name: topic.name })}
        </Link>
      }
    >
      <p className="ui-muted">{topic.owner_name ? t('topic.ownerClient', { name: topic.owner_name }) : t('topics.library')}</p>
      {(!topic.is_active || card.data.archived_by_parent) && <Alert tone="warning" title={t('question.topicArchivedHint')} />}
      <QuestionEditor
        key={topic.id}
        ownerClientId={topic.owner_client_id}
        defaults={emptyQuestion(topic.id)}
        submitLabel={t('common.create')}
        send={(body) => unwrap(api.POST('/questions', { body }))}
        onSaved={(q) => {
          toast.success(t('question.created', { id: q.id }))
          navigate(`/questions/${q.id}`, { replace: true })
        }}
      />
    </Card>
  )
}
