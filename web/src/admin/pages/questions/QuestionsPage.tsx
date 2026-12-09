import { Link } from 'wouter'

import { useI18n } from '../../i18n'
import { Card } from '../../ui/Card'
import { QuestionList } from './QuestionList'

/** Все вопросы банка (FR-Q-5). */
export default function QuestionsPage() {
  const { t } = useI18n()
  return (
    <Card
      title={t('questions.title')}
      extra={
        <Link href="/questions/import" className="ui-button ui-button--primary ui-button--md">
          {t('import.title')}
        </Link>
      }
    >
      <QuestionList />
    </Card>
  )
}
